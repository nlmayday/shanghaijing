import { create, fromJson, toJson, type DescMessage, type JsonValue, type MessageInitShape, type MessageShape } from "@bufbuild/protobuf";
import type { RequestIdGenerator } from "../../net";
import {
  ConfirmTakeoverRequestSchema,
  ConfirmTakeoverResponseSchema,
  CreateCharacterRequestSchema,
  CreateCharacterResponseSchema,
  ListCharactersRequestSchema,
  ListCharactersResponseSchema,
  LoginRequestSchema,
  LoginResponseSchema,
  LogoutRequestSchema,
  LogoutResponseSchema,
  RegisterRequestSchema,
  RegisterResponseSchema,
  SelectCharacterRequestSchema,
  SelectCharacterResponseSchema,
  type ConfirmTakeoverResponse,
  type CreateCharacterResponse,
  type ListCharactersResponse,
  type LoginResponse,
  type LogoutResponse,
  type RegisterResponse,
  type SelectCharacterResponse,
} from "../../gen/shj/v1/account_pb";
import { ErrorCode, ErrorReplySchema } from "../../gen/shj/v1/common_pb";
import { makeAccountError, type AccountError } from "./errors";

export type Result<T> = { readonly ok: true; readonly value: T } | { readonly ok: false; readonly error: AccountError };

export interface AccountClientDeps {
  readonly baseUrl: string;
  readonly fetch: typeof fetch;
  readonly requestIds: RequestIdGenerator;
  readonly deviceId: () => string;
  readonly clientBuild: string;
  /** 取当前会话令牌；没有时返回 null。 */
  readonly getToken: () => string | null;
}

export interface CreateCharacterInput {
  readonly name: string;
  readonly classId: string;
  readonly presetId: string;
}

export interface AccountClient {
  register(accountName: string, password: string): Promise<Result<RegisterResponse>>;
  login(accountName: string, password: string): Promise<Result<LoginResponse>>;
  logout(): Promise<Result<LogoutResponse>>;
  listCharacters(): Promise<Result<ListCharactersResponse>>;
  createCharacter(input: CreateCharacterInput, requestId?: string): Promise<Result<CreateCharacterResponse>>;
  selectCharacter(characterId: string): Promise<Result<SelectCharacterResponse>>;
  confirmTakeover(takeoverToken: string, confirm: boolean): Promise<Result<ConfirmTakeoverResponse>>;
}

const SERVICE = "shj.v1.AccountService";

function transportError(code: ErrorCode): AccountError {
  return makeAccountError(code, [], true);
}

function statusFallback(status: number): ErrorCode {
  return status === 503 ? ErrorCode.UNAVAILABLE : ErrorCode.INTERNAL;
}

async function readJson(res: Response): Promise<JsonValue | undefined> {
  try {
    return (await res.json()) as JsonValue;
  } catch {
    return undefined;
  }
}

export function createAccountClient(deps: AccountClientDeps): AccountClient {
  async function call<I extends DescMessage, O extends DescMessage>(
    method: string,
    reqSchema: I,
    resSchema: O,
    init: MessageInitShape<I>,
    authed: boolean,
  ): Promise<Result<MessageShape<O>>> {
    const headers: Record<string, string> = { "Content-Type": "application/json" };
    if (authed) {
      const token = deps.getToken();
      if (token) headers["Authorization"] = `Bearer ${token}`;
    }
    let res: Response;
    try {
      res = await deps.fetch(`${deps.baseUrl}/${SERVICE}/${method}`, {
        method: "POST",
        headers,
        body: JSON.stringify(toJson(reqSchema, create(reqSchema, init))),
      });
    } catch {
      // 不透传底层异常文本，避免把请求内容带进日志。
      return { ok: false, error: transportError(ErrorCode.UNAVAILABLE) };
    }
    const body = await readJson(res);
    if (!res.ok) return { ok: false, error: parseFailure(res.status, body) };
    if (body === undefined) return { ok: false, error: transportError(ErrorCode.UNAVAILABLE) };
    try {
      return { ok: true, value: fromJson(resSchema, body) };
    } catch {
      return { ok: false, error: transportError(ErrorCode.UNAVAILABLE) };
    }
  }

  return {
    register: (accountName, password) =>
      call("Register", RegisterRequestSchema, RegisterResponseSchema, {
        requestId: deps.requestIds(),
        accountName,
        password,
        deviceId: deps.deviceId(),
        clientBuild: deps.clientBuild,
      }, false),
    login: (accountName, password) =>
      call("Login", LoginRequestSchema, LoginResponseSchema, {
        accountName,
        password,
        deviceId: deps.deviceId(),
        clientBuild: deps.clientBuild,
      }, false),
    logout: () => call("Logout", LogoutRequestSchema, LogoutResponseSchema, {}, true),
    listCharacters: () => call("ListCharacters", ListCharactersRequestSchema, ListCharactersResponseSchema, {}, true),
    createCharacter: (input, requestId) =>
      call("CreateCharacter", CreateCharacterRequestSchema, CreateCharacterResponseSchema, {
        requestId: requestId ?? deps.requestIds(),
        name: input.name,
        classId: input.classId,
        appearance: { presetId: input.presetId },
      }, true),
    selectCharacter: (characterId) =>
      call("SelectCharacter", SelectCharacterRequestSchema, SelectCharacterResponseSchema, { characterId }, true),
    confirmTakeover: (takeoverToken, confirm) =>
      call("ConfirmTakeover", ConfirmTakeoverRequestSchema, ConfirmTakeoverResponseSchema, { takeoverToken, confirm }, false),
  };
}

function parseFailure(status: number, body: JsonValue | undefined): AccountError {
  if (body !== undefined) {
    try {
      const reply = fromJson(ErrorReplySchema, body);
      if (reply.code !== ErrorCode.UNSPECIFIED) return makeAccountError(reply.code, reply.fieldPaths, false);
    } catch {
      // 落到按状态码归类
    }
  }
  return makeAccountError(statusFallback(status), [], true);
}
