// 仅本设备的设置（P2-C11；02_requirements/15 §12 末段：分辨率、性能和音量默认按设备）。写浏览器本地存储，写法照 quest/quest-seen.ts：
// 存储不可用（无痕窗口、被禁用）或内容损坏时退回内存，界面照常工作，不报错。账号同步的项不进这里。
import { applyDevicePrefs, browserStorage, DEVICE_SETTINGS_KEY } from "../../device-prefs";
import { SETTING_DEFS, valueOf, type SettingDef, type SettingScope, type SettingValue, type SettingValues } from "./settings-model";

export type SettingsStorage = Pick<Storage, "getItem" | "setItem">;

export { DEVICE_SETTINGS_KEY };
/** 账号设置合同落地前，账号项暂存本地用的键（P2-C11 世界接线，总指挥 2026-12-02）；与设备项分开存，合同落地后改走服务端。 */
export const ACCOUNT_LOCAL_SETTINGS_KEY = "shj.settings.account_local";

export interface DeviceSettingsStore {
  /** 全部仅本设备项的当前值（不含账号同步项）。 */
  readonly get: () => SettingValues;
  readonly set: (id: string, value: SettingValue) => void;
  readonly reset: (ids: readonly string[]) => void;
  readonly subscribe: (listener: () => void) => () => void;
}


function parse(raw: string | null): Readonly<Record<string, unknown>> {
  if (raw === null) return {};
  try {
    const parsed: unknown = JSON.parse(raw);
    return typeof parsed === "object" && parsed !== null && !Array.isArray(parsed) ? (parsed as Record<string, unknown>) : {};
  } catch {
    return {};
  }
}

/** 旧版本地键名 → 现在的键（自动拾取改用服务端键，总指挥 2026-12-02）：新键没存过时读旧键。 */
const LEGACY_IDS: Readonly<Record<string, string>> = {
  auto_pickup_enabled: "auto_pick",
  auto_pickup_equipment: "auto_pick_equipment",
  auto_pickup_soul: "auto_pick_soul",
  auto_pickup_material: "auto_pick_material",
  auto_pickup_min_quality: "auto_pick_min_quality",
};

function load(storage: SettingsStorage | null, key: string, defs: readonly SettingDef[]): SettingValues {
  let saved: Readonly<Record<string, unknown>> = {};
  try {
    saved = parse(storage?.getItem(key) ?? null);
  } catch {
    saved = {};
  }
  const raw = (id: string): unknown => saved[id] ?? (LEGACY_IDS[id] === undefined ? undefined : saved[LEGACY_IDS[id]]);
  return Object.fromEntries(defs.map((d) => [d.id, valueOf(d, raw(d.id))]));
}

function save(storage: SettingsStorage | null, key: string, values: SettingValues): void {
  try {
    storage?.setItem(key, JSON.stringify(values));
  } catch {
    // 存不下就只留在内存里：设备偏好不是资产事实。
  }
}

/** 某一范围的设置项存在本地存储的一个键下；只认该范围的项，其余的 set 忽略。 */
function createLocalStore(storage: SettingsStorage | null, key: string, scope: SettingScope): DeviceSettingsStore {
  const defs = SETTING_DEFS.filter((d) => d.scope === scope);
  let current = load(storage, key, defs);
  const listeners = new Set<() => void>();
  const commit = (next: SettingValues): void => {
    current = next;
    save(storage, key, current);
    listeners.forEach((l) => l());
  };
  return {
    get: () => current,
    set: (id, value) => {
      const def = defs.find((d) => d.id === id);
      if (def !== undefined) commit({ ...current, [id]: valueOf(def, value) });
    },
    reset: (ids) => commit(Object.fromEntries(defs.map((d) => [d.id, ids.includes(d.id) ? d.defaultValue : (current[d.id] ?? d.defaultValue)]))),
    subscribe: (listener) => {
      listeners.add(listener);
      return () => listeners.delete(listener);
    },
  };
}

/** 设备设置；有页面时把字号、对比度、色觉、动效作用到根节点，之后每次修改都重新作用（UI-SET-003 实时预览）。 */
export function createDeviceSettingsStore(storage: SettingsStorage | null): DeviceSettingsStore {
  const store = createLocalStore(storage, DEVICE_SETTINGS_KEY, "device");
  if (typeof document !== "undefined") {
    const apply = (): void => applyDevicePrefs(store.get(), document.documentElement);
    apply();
    store.subscribe(apply);
  }
  return store;
}

/** 账号项暂存本地（合同落地前）：同一套读写规则，另一个键，只含账号项。 */
export function createLocalAccountSettingsStore(storage: SettingsStorage | null): DeviceSettingsStore {
  return createLocalStore(storage, ACCOUNT_LOCAL_SETTINGS_KEY, "account");
}

/** 取浏览器本地存储；访问本身可能抛错（站点数据被禁用），取不到时返回 null。 */
export function browserSettingsStorage(): SettingsStorage | null {
  return browserStorage();
}
