// 仅本设备的设置（P2-C11；02_requirements/15 §12 末段：分辨率、性能和音量默认按设备）。写浏览器本地存储，写法照 quest/quest-seen.ts：
// 存储不可用（无痕窗口、被禁用）或内容损坏时退回内存，界面照常工作，不报错。账号同步的项不进这里。
import { SETTING_DEFS, valueOf, type SettingValue, type SettingValues } from "./settings-model";

export type SettingsStorage = Pick<Storage, "getItem" | "setItem">;

export const DEVICE_SETTINGS_KEY = "shj.settings.device";

export interface DeviceSettingsStore {
  /** 全部仅本设备项的当前值（不含账号同步项）。 */
  readonly get: () => SettingValues;
  readonly set: (id: string, value: SettingValue) => void;
  readonly reset: (ids: readonly string[]) => void;
  readonly subscribe: (listener: () => void) => () => void;
}

const DEVICE_DEFS = SETTING_DEFS.filter((d) => d.scope === "device");

function parse(raw: string | null): Readonly<Record<string, unknown>> {
  if (raw === null) return {};
  try {
    const parsed: unknown = JSON.parse(raw);
    return typeof parsed === "object" && parsed !== null && !Array.isArray(parsed) ? (parsed as Record<string, unknown>) : {};
  } catch {
    return {};
  }
}

function load(storage: SettingsStorage | null): SettingValues {
  let saved: Readonly<Record<string, unknown>> = {};
  try {
    saved = parse(storage?.getItem(DEVICE_SETTINGS_KEY) ?? null);
  } catch {
    saved = {};
  }
  return Object.fromEntries(DEVICE_DEFS.map((d) => [d.id, valueOf(d, saved[d.id])]));
}

function save(storage: SettingsStorage | null, values: SettingValues): void {
  try {
    storage?.setItem(DEVICE_SETTINGS_KEY, JSON.stringify(values));
  } catch {
    // 存不下就只留在内存里：设备偏好不是资产事实。
  }
}

export function createDeviceSettingsStore(storage: SettingsStorage | null): DeviceSettingsStore {
  let current = load(storage);
  const listeners = new Set<() => void>();
  const commit = (next: SettingValues): void => {
    current = next;
    save(storage, current);
    listeners.forEach((l) => l());
  };
  return {
    get: () => current,
    set: (id, value) => {
      const def = DEVICE_DEFS.find((d) => d.id === id);
      if (def !== undefined) commit({ ...current, [id]: valueOf(def, value) });
    },
    reset: (ids) => commit(Object.fromEntries(DEVICE_DEFS.map((d) => [d.id, ids.includes(d.id) ? d.defaultValue : (current[d.id] ?? d.defaultValue)]))),
    subscribe: (listener) => {
      listeners.add(listener);
      return () => listeners.delete(listener);
    },
  };
}

/** 取浏览器本地存储；访问本身可能抛错（站点数据被禁用），取不到时返回 null。 */
export function browserSettingsStorage(): SettingsStorage | null {
  try {
    return typeof window === "undefined" ? null : window.localStorage;
  } catch {
    return null;
  }
}
