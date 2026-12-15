import type { RequestIdGenerator } from "../../net";
import type {
  ConfirmTakeoverResponse,
  CreateCharacterResponse,
  DeleteCharacterResponse,
  GetCharacterDeleteViewResponse,
  ListCharacterLifecyclesResponse,
  ListCharactersResponse,
  LoginResponse,
  LogoutResponse,
  RegisterResponse,
  RestoreCharacterResponse,
  ReverifyIdentityResponse,
  SelectCharacterResponse,
} from "../../gen/shj/v1/account_pb";
import {
  CharacterAppearanceSpec,
  ConfirmTakeoverRequestSpec,
  ConfirmTakeoverResponseSpec,
  CreateCharacterRequestSpec,
  CreateCharacterResponseSpec,
  ErrorReplySpec,
  ListCharactersRequestSpec,
  ListCharactersResponseSpec,
  LoginRequestSpec,
  LoginResponseSpec,
  LogoutRequestSpec,
  LogoutResponseSpec,
  RegisterRequestSpec,
  RegisterResponseSpec,
  SelectCharacterRequestSpec,
  SelectCharacterResponseSpec,
} from "../../protocol/account-json";
import { ErrorCode } from "../../protocol/enums";
import {
  DeleteCharacterRequestSpec,
  DeleteCharacterResponseSpec,
  GetCharacterDeleteViewRequestSpec,
  GetCharacterDeleteViewResponseSpec,
  ListCharacterLifecyclesRequestSpec,
  ListCharacterLifecyclesResponseSpec,
  RestoreCharacterRequestSpec,
  RestoreCharacterResponseSpec,
  ReverifyIdentityRequestSpec,
  ReverifyIdentityResponseSpec,
  ReverifyPurpose,
} from "../../protocol/lifecycle-json";
import { createMessage, decodeMessage, encodeMessage, type MessageInit, type MessageSpec } from "../../protocol/json-codec";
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

export interface DeleteCharacterInput {
  readonly characterId: string;
  readonly confirmName: string;
  /** ReverifyIdentity 换来的一次性令牌；只用于这一次请求。 */
  readonly reverifyToken: string;
}

export interface AccountClient {
  register(accountName: string, password: string): Promise<Result<RegisterResponse>>;
  login(accountName: string, password: string): Promise<Result<LoginResponse>>;
  logout(): Promise<Result<LogoutResponse>>;
  listCharacters(): Promise<Result<ListCharactersResponse>>;
  createCharacter(input: CreateCharacterInput, requestId?: string): Promise<Result<CreateCharacterResponse>>;
  selectCharacter(characterId: string): Promise<Result<SelectCharacterResponse>>;
  confirmTakeover(takeoverToken: string, confirm: boolean): Promise<Result<ConfirmTakeoverResponse>>;
  listCharacterLifecycles(): Promise<Result<ListCharacterLifecyclesResponse>>;
  getDeleteView(characterId: string): Promise<Result<GetCharacterDeleteViewResponse>>;
  /** 用账号口令换删除角色用的一次性令牌；口令只出现在这一次请求体里。 */
  reverifyIdentity(password: string, characterId: string): Promise<Result<ReverifyIdentityResponse>>;
  deleteCharacter(input: DeleteCharacterInput, requestId?: string): Promise<Result<DeleteCharacterResponse>>;
  restoreCharacter(characterId: string, requestId?: string): Promise<Result<RestoreCharacterResponse>>;
}

const SERVICE = "shj.v1.AccountService";

function transportError(code: ErrorCode): AccountError {
  return makeAccountError(code, [], true);
}

function statusFallback(status: number): ErrorCode {
  return status === 503 ? ErrorCode.UNAVAILABLE : ErrorCode.INTERNAL;
}

async function readJson(res: Response): Promise<unknown> {
  try {
    return (await res.json()) as unknown;
  } catch {
    return undefined;
  }
}

export function createAccountClient(deps: AccountClientDeps): AccountClient {
  async function call<I, O>(
    method: string,
    reqSpec: MessageSpec<I>,
    resSpec: MessageSpec<O>,
    init: MessageInit<I>,
    authed: boolean,
  ): Promise<Result<O>> {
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
        body: JSON.stringify(encodeMessage(reqSpec, createMessage(reqSpec, init))),
      });
    } catch {
      // 不透传底层异常文本，避免把请求内容带进日志。
      return { ok: false, error: transportError(ErrorCode.UNAVAILABLE) };
    }
    const body = await readJson(res);
    if (!res.ok) return { ok: false, error: parseFailure(res.status, body) };
    if (body === undefined) return { ok: false, error: transportError(ErrorCode.UNAVAILABLE) };
    try {
      return { ok: true, value: decodeMessage(resSpec, body) };
    } catch {
      return { ok: false, error: transportError(ErrorCode.UNAVAILABLE) };
    }
  }

  return {
    register: (accountName, password) =>
      call("Register", RegisterRequestSpec, RegisterResponseSpec, {
        requestId: deps.requestIds(),
        accountName,
        password,
        deviceId: deps.deviceId(),
        clientBuild: deps.clientBuild,
      }, false),
    login: (accountName, password) =>
      call("Login", LoginRequestSpec, LoginResponseSpec, {
        accountName,
        password,
        deviceId: deps.deviceId(),
        clientBuild: deps.clientBuild,
      }, false),
    logout: () => call("Logout", LogoutRequestSpec, LogoutResponseSpec, {}, true),
    listCharacters: () => call("ListCharacters", ListCharactersRequestSpec, ListCharactersResponseSpec, {}, true),
    createCharacter: (input, requestId) =>
      call("CreateCharacter", CreateCharacterRequestSpec, CreateCharacterResponseSpec, {
        requestId: requestId ?? deps.requestIds(),
        name: input.name,
        classId: input.classId,
        appearance: createMessage(CharacterAppearanceSpec, { presetId: input.presetId }),
      }, true),
    selectCharacter: (characterId) =>
      call("SelectCharacter", SelectCharacterRequestSpec, SelectCharacterResponseSpec, { characterId }, true),
    confirmTakeover: (takeoverToken, confirm) =>
      call("ConfirmTakeover", ConfirmTakeoverRequestSpec, ConfirmTakeoverResponseSpec, { takeoverToken, confirm }, false),
    listCharacterLifecycles: () =>
      call("ListCharacterLifecycles", ListCharacterLifecyclesRequestSpec, ListCharacterLifecyclesResponseSpec, {}, true),
    getDeleteView: (characterId) =>
      call("GetCharacterDeleteView", GetCharacterDeleteViewRequestSpec, GetCharacterDeleteViewResponseSpec, { characterId }, true),
    reverifyIdentity: (password, characterId) =>
      call("ReverifyIdentity", ReverifyIdentityRequestSpec, ReverifyIdentityResponseSpec, {
        requestId: deps.requestIds(),
        password,
        purpose: ReverifyPurpose.DELETE_CHARACTER,
        characterId,
        deviceId: deps.deviceId(),
      }, true),
    deleteCharacter: (input, requestId) =>
      call("DeleteCharacter", DeleteCharacterRequestSpec, DeleteCharacterResponseSpec, {
        requestId: requestId ?? deps.requestIds(),
        characterId: input.characterId,
        confirmName: input.confirmName,
        reverifyToken: input.reverifyToken,
      }, true),
    restoreCharacter: (characterId, requestId) =>
      call("RestoreCharacter", RestoreCharacterRequestSpec, RestoreCharacterResponseSpec, {
        requestId: requestId ?? deps.requestIds(),
        characterId,
      }, true),
  };
}

function parseFailure(status: number, body: unknown): AccountError {
  if (body !== undefined) {
    try {
      const reply = decodeMessage(ErrorReplySpec, body);
      if (reply.code !== ErrorCode.UNSPECIFIED) return makeAccountError(reply.code, reply.fieldPaths, false);
    } catch {
      // 落到按状态码归类
    }
  }
  return makeAccountError(statusFallback(status), [], true);
}
