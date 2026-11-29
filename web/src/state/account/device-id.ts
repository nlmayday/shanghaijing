import { randomSessionId } from "../../net/request-id";

// 设备 ID（DEC-2026-115）：首次生成后存 localStorage，之后复用；存储不可用时退回本次会话内存里的 ID。
export const DEVICE_ID_KEY = "shj.device_id";

export interface DeviceIdStorage {
  getItem(key: string): string | null;
  setItem(key: string, value: string): void;
}

export interface DeviceIdDeps {
  /** 取存储；浏览器禁用存储时访问 localStorage 本身就会抛错，所以用函数。 */
  readonly storage: () => DeviceIdStorage | null;
  readonly randomUUID: () => string;
}

function readStored(deps: DeviceIdDeps): string | null {
  try {
    const value = deps.storage()?.getItem(DEVICE_ID_KEY) ?? null;
    return value !== null && value.length > 0 ? value : null;
  } catch {
    return null;
  }
}

function writeStored(deps: DeviceIdDeps, id: string): void {
  try {
    deps.storage()?.setItem(DEVICE_ID_KEY, id);
  } catch {
    // 存储不可用：这个 ID 只在本次会话内有效，登录照常。
  }
}

export function createDeviceId(deps: DeviceIdDeps): () => string {
  let cached: string | null = null;
  return () => {
    if (cached !== null) return cached;
    const stored = readStored(deps);
    if (stored !== null) {
      cached = stored;
      return stored;
    }
    const fresh = deps.randomUUID();
    cached = fresh;
    writeStored(deps, fresh);
    return fresh;
  };
}

/** 浏览器默认：localStorage 与 crypto.randomUUID（非安全上下文没有它时用 getRandomValues 拼 UUID）。 */
export function browserDeviceId(): () => string {
  return createDeviceId({
    storage: () => window.localStorage,
    randomUUID: () => (typeof crypto.randomUUID === "function" ? crypto.randomUUID() : randomSessionId()),
  });
}
