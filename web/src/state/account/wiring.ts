import { createRequestIdGenerator } from "../../net/request-id";
import { createAccountClient } from "./client";
import { browserDeviceId } from "./device-id";
import { createAccountStore, type AccountStore, type SessionStorageLike } from "./store";

export interface AccountWiringOptions {
  readonly baseUrl: string;
  readonly clientBuild: string;
  readonly fetch?: typeof fetch;
  /** 会话令牌存放处；传 null 表示只留内存。默认用浏览器 sessionStorage（不可用时退回内存）。 */
  readonly sessionStorage?: SessionStorageLike | null;
  readonly deviceId?: () => string;
  readonly now?: () => number;
}

function defaultSessionStorage(): SessionStorageLike | null {
  try {
    return window.sessionStorage;
  } catch {
    return null;
  }
}

/** 账号状态层的默认接线：HTTP 客户端 + 设备 ID + 请求 ID 生成器 + 会话存储。 */
export function createAccountStoreWiring(options: AccountWiringOptions): AccountStore {
  const requestIds = createRequestIdGenerator();
  let storeRef: AccountStore | null = null;
  const client = createAccountClient({
    baseUrl: options.baseUrl,
    fetch: options.fetch ?? ((input, init) => fetch(input, init)),
    requestIds,
    deviceId: options.deviceId ?? browserDeviceId(),
    clientBuild: options.clientBuild,
    getToken: () => {
      const session = storeRef?.get().session;
      return session?.status === "authenticated" ? session.token : null;
    },
  });
  const storage = options.sessionStorage === undefined ? defaultSessionStorage() : options.sessionStorage;
  const store = createAccountStore({
    client,
    now: options.now ?? (() => Date.now()),
    newRequestId: requestIds,
    ...(storage === null ? {} : { storage }),
  });
  storeRef = store;
  return store;
}
