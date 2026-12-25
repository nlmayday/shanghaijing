import type { CharacterDeleteView, CharacterLifecycle, CharacterSummary, ListAnnouncementsResponse, ListServersResponse, SelectCharacterResponse } from "../../gen/shj/v1/account_pb";
import type { LifecycleCtx } from "./lifecycle-actions";

/** 删除与恢复按需加载（只在选角屏用到）。 */
const lifecycleActions = () => import("./lifecycle-actions");
import { LoginOutcome } from "../../protocol/enums";
import type { AccountClient, CreateCharacterInput } from "./client";
import { makeAccountError, settlingTimeoutError, type AccountError } from "./errors";
import settlingConfig from "./settling-config.json";
import { ErrorCode } from "../../protocol/enums";
import type { Result } from "./client";

export type SessionState =
  | { readonly status: "anonymous" }
  | { readonly status: "authenticated"; readonly accountId: string; readonly token: string; readonly expiresAtMs: number }
  | {
      readonly status: "takeover-pending";
      readonly accountId: string;
      readonly takeoverToken: string;
      readonly takeoverExpiresAtMs: number;
    };

export type RosterState =
  | { readonly status: "idle" }
  | { readonly status: "loading" }
  | {
      readonly status: "ready";
      readonly characters: readonly CharacterSummary[];
      readonly slotCount: number;
      readonly openClassIds: readonly string[];
    }
  | { readonly status: "error"; readonly error: AccountError };

export type AccountAction =
  | "register"
  | "login"
  | "logout"
  | "list"
  | "create"
  | "select"
  | "takeover"
  | "delete-view"
  | "delete"
  | "restore";

/** 删除角色的提交：口令只在这一次调用里用，不进状态。 */
export interface DeleteCharacterInput {
  readonly characterId: string;
  readonly confirmName: string;
  readonly password: string;
}

export type OperationState =
  | { readonly status: "idle" }
  | { readonly status: "pending"; readonly action: AccountAction }
  | { readonly status: "failed"; readonly action: AccountAction; readonly error: AccountError }
  | { readonly status: "done"; readonly action: AccountAction };

export interface PendingTicket {
  readonly ticket: string;
  readonly expiresAtMs: number;
  readonly gatewayPath: string;
}

export interface AccountState {
  readonly session: SessionState;
  readonly roster: RosterState;
  /** 每个角色的生命周期（回收期、到期时刻、能否恢复），按角色 ID；服务端给什么存什么。 */
  readonly lifecycles: Readonly<Record<string, CharacterLifecycle>>;
  readonly operation: OperationState;
  /** 最近一次选角换到的连接票据；一次性，交给网络层后即清除。 */
  readonly pendingTicket: PendingTicket | null;
}

export interface SessionStorageLike {
  getItem(key: string): string | null;
  setItem(key: string, value: string): void;
  removeItem(key: string): void;
}

export interface AccountStoreDeps {
  readonly client: AccountClient;
  readonly now: () => number;
  readonly storage?: SessionStorageLike;
  readonly newRequestId: () => string;
  /** 重试间隔的等待；测试里替换成不真等的版本。 */
  readonly sleep?: (ms: number) => Promise<void>;
  /** 握手下发的 request_timeout_ms；不传则用 noteRequestTimeoutMs 记下的值，都没有用配置里的默认。 */
  readonly requestTimeoutMs?: () => number | null;
}

export interface RegistrationAgreement {
  readonly version: number;
  /** 协议正文的文案键（正文在客户端文案表）。 */
  readonly documentKey: string;
}

export interface AccountStore {
  get(): AccountState;
  subscribe(listener: () => void): () => void;
  restore(): void;
  /** agreementVersion：玩家勾选同意的协议版本（取自 registrationAgreement，P2-B18）。 */
  register(accountName: string, password: string, agreementVersion: number): Promise<boolean>;
  /** 当前注册协议；取不到为 null。不进状态，注册页自己保存。 */
  registrationAgreement(): Promise<RegistrationAgreement | null>;
  /** P2-B18：区服列表与公告的服务端视图；取不到为 null。不进状态，登录页自己保存。 */
  listServers(): Promise<ListServersResponse | null>;
  listAnnouncements(): Promise<ListAnnouncementsResponse | null>;
  login(accountName: string, password: string): Promise<boolean>;
  logout(): Promise<void>;
  /** 会话已在别处结束（被顶号、登录失效）：只在本地清空会话、角色列表与存储，不发请求。 */
  endSession(): void;
  refreshCharacters(): Promise<boolean>;
  createCharacter(input: CreateCharacterInput): Promise<boolean>;
  /** 选角；遇到 AUTH_CHARACTER_SETTLING 自动重试（有上限）。选角不触发顶号确认，顶号只走登录返回的 TAKEOVER_REQUIRED。 */
  selectCharacter(characterId: string): Promise<boolean>;
  /** 记下握手下发的 request_timeout_ms，之后的选角重试上限按它算。 */
  noteRequestTimeoutMs(ms: number): void;
  confirmTakeover(confirm: boolean): Promise<boolean>;
  /** 取删除确认框的内容；失败返回 null，原因在 operation（action 为 delete-view）。 */
  loadDeleteView(characterId: string): Promise<CharacterDeleteView | null>;
  /**
   * 删除角色：用口令换一次性令牌（ReverifyIdentity），再带令牌与角色名提交。
   * 口令与令牌只活在这次调用里；request_id 由调用方给，同一次确认重试沿用同一个。
   */
  deleteCharacter(input: DeleteCharacterInput, requestId: string): Promise<boolean>;
  restoreCharacter(characterId: string, requestId: string): Promise<boolean>;
  takeTicket(): PendingTicket | null;
  /** 给埋点与日志用的快照：不含任何令牌。 */
  redacted(): Record<string, unknown>;
}

const INITIAL: AccountState = {
  session: { status: "anonymous" },
  roster: { status: "idle" },
  lifecycles: {},
  operation: { status: "idle" },
  pendingTicket: null,
};

/** 会话存储里只放会话令牌；顶号确认令牌与连接票据只在内存。 */
const STORAGE_KEY = "shj.account.session";

const SETTLING = settlingConfig;
const defaultSleep = (ms: number): Promise<void> => new Promise((resolve) => setTimeout(resolve, ms));

const SESSION_ENDED: ReadonlySet<string> = new Set(["session-expired"]);

interface StoredSession {
  readonly accountId: string;
  readonly token: string;
  readonly expiresAtMs: number;
}

function parseStored(raw: string | null): StoredSession | null {
  if (raw === null) return null;
  try {
    const v = JSON.parse(raw) as Partial<StoredSession>;
    if (typeof v.accountId === "string" && typeof v.token === "string" && typeof v.expiresAtMs === "number") {
      return { accountId: v.accountId, token: v.token, expiresAtMs: v.expiresAtMs };
    }
  } catch {
    // 损坏的存储视为没有
  }
  return null;
}

export function createAccountStore(deps: AccountStoreDeps): AccountStore {
  let state: AccountState = INITIAL;
  const listeners = new Set<() => void>();
  const inflight = new Map<AccountAction, Promise<boolean>>();
  let createAttempt: { readonly key: string; readonly requestId: string } | null = null;
  let knownRequestTimeoutMs: number | null = null;

  const commit = (patch: Partial<AccountState>): void => {
    state = Object.freeze({ ...state, ...patch });
    listeners.forEach((fn) => fn());
  };

  const persist = (session: SessionState): void => {
    try {
      if (session.status === "authenticated") {
        const v: StoredSession = { accountId: session.accountId, token: session.token, expiresAtMs: session.expiresAtMs };
        deps.storage?.setItem(STORAGE_KEY, JSON.stringify(v));
      } else {
        deps.storage?.removeItem(STORAGE_KEY);
      }
    } catch {
      // 会话存储不可用时只留内存
    }
  };

  const setSession = (session: SessionState): void => {
    persist(session);
    commit({ session });
  };

  const clearAll = (): void => {
    createAttempt = null;
    persist({ status: "anonymous" });
    commit({ session: { status: "anonymous" }, roster: INITIAL.roster, lifecycles: {}, pendingTicket: null });
  };

  const fail = (action: AccountAction, error: AccountError): false => {
    if (SESSION_ENDED.has(error.kind) || (action === "takeover" && error.kind === "takeover-expired")) {
      if (action === "takeover") setSession({ status: "anonymous" });
      else clearAll();
    }
    commit({ operation: { status: "failed", action, error } });
    return false;
  };

  const token = (): string | null => (state.session.status === "authenticated" ? state.session.token : null);

  /** 同一动作在等待期间重复调用，共用同一次请求。 */
  const run = (action: AccountAction, task: () => Promise<boolean>): Promise<boolean> => {
    const existing = inflight.get(action);
    if (existing) return existing;
    commit({ operation: { status: "pending", action } });
    const p = task().finally(() => inflight.delete(action));
    inflight.set(action, p);
    return p;
  };

  const needSession = (action: AccountAction): boolean => {
    if (token() !== null) return true;
    fail(action, makeAccountError(ErrorCode.AUTH_SESSION_INVALID, [], false));
    return false;
  };

  const done = (action: AccountAction): true => {
    commit({ operation: { status: "done", action } });
    return true;
  };

  const applyResult = <T,>(action: AccountAction, r: Result<T>, onOk: (v: T) => void): boolean => {
    if (!r.ok) return fail(action, r.error);
    onOk(r.value);
    return done(action);
  };

  const ctx: LifecycleCtx = { client: deps.client, state: () => state, commit, fail, needSession, applyResult };

  const sleep = deps.sleep ?? defaultSleep;

  /**
   * 旧会话的角色还没退出完（AUTH_CHARACTER_SETTLING）：间隔递增地自动重试，
   * 总等待不超过 request_timeout_ms 的两倍；到上限仍不行就报“角色正在退出”，不无限重试（DEC-2026-132）。
   * 等待期间操作状态保持进行中。
   */
  const selectWithSettlingRetry = async (characterId: string): Promise<Result<SelectCharacterResponse>> => {
    const timeoutMs = deps.requestTimeoutMs?.() ?? knownRequestTimeoutMs ?? SETTLING.fallbackRequestTimeoutMs;
    const budgetMs = timeoutMs * SETTLING.budgetFactor;
    let waited = 0;
    let delay: number = SETTLING.baseDelayMs;
    for (;;) {
      const r = await deps.client.selectCharacter(characterId);
      if (r.ok || r.error.code !== ErrorCode.AUTH_CHARACTER_SETTLING) return r;
      const step = Math.min(delay, budgetMs - waited);
      if (step <= 0) return { ok: false, error: settlingTimeoutError() };
      await sleep(step);
      waited += step;
      delay = Math.min(delay * SETTLING.growthFactor, SETTLING.maxDelayMs);
    }
  };

  const store: AccountStore = {
    get: () => state,
    subscribe(listener) {
      listeners.add(listener);
      return () => listeners.delete(listener);
    },
    restore() {
      let stored: StoredSession | null = null;
      try {
        stored = parseStored(deps.storage?.getItem(STORAGE_KEY) ?? null);
      } catch {
        stored = null;
      }
      if (stored && stored.expiresAtMs > deps.now()) {
        commit({ session: { status: "authenticated", ...stored } });
      } else {
        persist({ status: "anonymous" });
      }
    },
    register: (name, password, agreementVersion) =>
      run("register", async () => applyResult("register", await deps.client.register(name, password, agreementVersion), () => undefined)),
    listServers: async () => {
      const r = await deps.client.listServers();
      return r.ok ? r.value : null;
    },
    listAnnouncements: async () => {
      const r = await deps.client.listAnnouncements();
      return r.ok ? r.value : null;
    },
    registrationAgreement: async () => {
      const r = await deps.client.registrationAgreement();
      return r.ok ? { version: r.value.agreementVersion, documentKey: r.value.documentKey } : null;
    },
    login: (name, password) =>
      run("login", async () =>
        applyResult("login", await deps.client.login(name, password), (r) => {
          if (r.outcome === LoginOutcome.TAKEOVER_REQUIRED) {
            setSession({
              status: "takeover-pending",
              accountId: r.accountId,
              takeoverToken: r.takeoverToken,
              takeoverExpiresAtMs: Number(r.takeoverExpiresAtUnixMs),
            });
          } else {
            setSession({
              status: "authenticated",
              accountId: r.accountId,
              token: r.sessionToken,
              expiresAtMs: Number(r.sessionExpiresAtUnixMs),
            });
          }
        }),
      ),
    endSession: () => clearAll(),
    async logout() {
      await run("logout", async () => {
        if (token() !== null) await deps.client.logout();
        clearAll();
        return done("logout");
      });
    },
    refreshCharacters: () =>
      run("list", async () => {
        if (!needSession("list")) return false;
        commit({ roster: { status: "loading" } });
        // 角色列表与生命周期并行取；回收期中的角色也在列表里，缺了生命周期就分不出来，所以任一失败都算失败。
        const [r, life] = await Promise.all([deps.client.listCharacters(), deps.client.listCharacterLifecycles()]);
        const error = !r.ok ? r.error : !life.ok ? life.error : null;
        if (error !== null || !r.ok || !life.ok) {
          const failed = fail("list", error ?? makeAccountError(ErrorCode.INTERNAL, [], true));
          if (state.session.status === "authenticated" && error !== null) commit({ roster: { status: "error", error } });
          return failed;
        }
        return applyResult("list", r, (v) =>
          commit({
            roster: { status: "ready", characters: v.characters, slotCount: v.slotCount, openClassIds: v.openClassIds },
            lifecycles: Object.fromEntries(life.value.lifecycles.map((l) => [l.characterId, l])),
          }),
        );
      }),
    createCharacter: (input) =>
      run("create", async () => {
        if (!needSession("create")) return false;
        const key = `${input.name}\u0000${input.classId}\u0000${input.presetId}`;
        // 同一份输入失败后重试沿用 request_id，服务端按它幂等。
        const attempt = createAttempt?.key === key ? createAttempt : { key, requestId: deps.newRequestId() };
        createAttempt = attempt;
        const r = await deps.client.createCharacter(input, attempt.requestId);
        if (r.ok || !r.error.transport) createAttempt = null;
        return applyResult("create", r, (v) => {
          const prev = state.roster.status === "ready" ? state.roster : null;
          if (prev && v.character) commit({ roster: { ...prev, characters: [...prev.characters, v.character] } });
        });
      }),
    noteRequestTimeoutMs(ms) {
      if (Number.isFinite(ms) && ms > 0) knownRequestTimeoutMs = ms;
    },
    selectCharacter: (characterId) =>
      run("select", async () => {
        if (!needSession("select")) return false;
        return applyResult("select", await selectWithSettlingRetry(characterId), (v) =>
          commit({
            pendingTicket: {
              ticket: v.connectionTicket,
              expiresAtMs: Number(v.ticketExpiresAtUnixMs),
              gatewayPath: v.gatewayPath,
            },
          }),
        );
      }),
    confirmTakeover: (confirm) =>
      run("takeover", async () => {
        const s = state.session;
        if (s.status !== "takeover-pending") return fail("takeover", makeAccountError(ErrorCode.AUTH_TAKEOVER_EXPIRED, [], false));
        return applyResult("takeover", await deps.client.confirmTakeover(s.takeoverToken, confirm), (v) => {
          if (confirm && v.sessionToken !== "") {
            setSession({
              status: "authenticated",
              accountId: s.accountId,
              token: v.sessionToken,
              expiresAtMs: Number(v.sessionExpiresAtUnixMs),
            });
          } else {
            setSession({ status: "anonymous" });
          }
        });
      }),
    loadDeleteView(characterId) {
      let view: CharacterDeleteView | null = null;
      return run("delete-view", () => lifecycleActions().then((m) => m.deleteViewTask(ctx, characterId, (v) => (view = v)))).then((okay) => (okay ? view : null));
    },
    deleteCharacter: (input, requestId) => run("delete", () => lifecycleActions().then((m) => m.deleteTask(ctx, input, requestId))),
    restoreCharacter: (characterId, requestId) => run("restore", () => lifecycleActions().then((m) => m.restoreTask(ctx, characterId, requestId))),
    takeTicket() {
      const t = state.pendingTicket;
      if (t) commit({ pendingTicket: null });
      return t;
    },
    redacted() {
      const { session, roster, operation, pendingTicket } = state;
      return {
        session: session.status === "anonymous" ? { status: session.status } : { status: session.status, accountId: session.accountId },
        roster: roster.status === "ready" ? { status: roster.status, count: roster.characters.length } : { status: roster.status },
        operation:
          operation.status === "failed"
            ? { status: operation.status, action: operation.action, code: operation.error.code, kind: operation.error.kind }
            : operation,
        hasTicket: pendingTicket !== null,
      };
    },
  };
  return store;
}
