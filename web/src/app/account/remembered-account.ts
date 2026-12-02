// 记住账号：只存账号名（不存口令），存在浏览器本地；存储不可用（隐私窗口、被拦）时静默退化为不记住。
const KEY = "shj.remembered-account";

export interface KeyValueStorage {
  getItem(key: string): string | null;
  setItem(key: string, value: string): void;
  removeItem(key: string): void;
}

export function browserStorage(): KeyValueStorage | null {
  try {
    return window.localStorage;
  } catch {
    return null;
  }
}

export function readRememberedAccount(storage: KeyValueStorage | null): string | null {
  if (storage === null) return null;
  try {
    const v = storage.getItem(KEY);
    return v !== null && v.length > 0 ? v : null;
  } catch {
    return null;
  }
}

export function writeRememberedAccount(storage: KeyValueStorage | null, accountName: string): void {
  try {
    storage?.setItem(KEY, accountName);
  } catch {
    // 存不了就不记住，不影响登录。
  }
}

export function clearRememberedAccount(storage: KeyValueStorage | null): void {
  try {
    storage?.removeItem(KEY);
  } catch {
    // 同上。
  }
}
