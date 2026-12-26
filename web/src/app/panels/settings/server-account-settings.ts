// 账号同步类设置（P2-C11，P2-B16）：以服务端 SettingsView 为准，改动只发 SettingsWrite（带期望版本），不在本地先改。
// 服务端视图到达前读本地暂存（createLocalAccountSettingsStore）；视图第一次到达且服务端从未写过（version 0）时，
// 把本地暂存里调过的值（与默认不同的）写上去一次，服务端已有值就以服务端为准（总指挥 2026-12-26）。迁移只做一次，记在本地。
import type { SettingsView } from "../../../gen/shj/v1/asset_pb";
import type { SettingValue as WireValue } from "../../../gen/shj/v1/asset_types_pb";
import type { AccountSettingsWrite } from "../../../state/asset/settings-commands";
import { SETTING_DEFS, valueOf, type SettingDef, type SettingValue, type SettingValues } from "./settings-model";
import type { DeviceSettingsStore, SettingsStorage } from "./settings-store";

export type { AccountSettingsWrite };

/** 本地记“已迁移到服务端”的键。 */
export const ACCOUNT_SETTINGS_MIGRATED_KEY = "shj.settings.account_migrated";

export interface ServerAccountSettingsDeps {
  /** 资产会话里的设置视图；还没收到为 null。 */
  readonly view: () => SettingsView | null;
  readonly subscribe: (listener: () => void) => () => void;
  /** 发 SettingsWrite（资产命令）。 */
  readonly send: (write: AccountSettingsWrite) => void;
  /** 视图到达前的本地暂存，也是迁移的来源。 */
  readonly local: DeviceSettingsStore;
  readonly storage: SettingsStorage | null;
  /** 同步中的键（设置窗口在这些项旁显示“同步中”）。 */
  readonly pendingKeys: () => readonly string[];
}

const ACCOUNT_DEFS: readonly SettingDef[] = SETTING_DEFS.filter((d) => d.scope === "account");

function wireOf(def: SettingDef, value: SettingValue): Pick<WireValue, "key" | "value"> {
  if (def.kind === "toggle") return { key: def.id, value: { case: "boolValue", value: value === true } };
  if (def.kind === "range") return { key: def.id, value: { case: "intValue", value: BigInt(Number(value)) } };
  return { key: def.id, value: { case: "stringValue", value: String(value) } };
}

function plain(v: WireValue["value"]): unknown {
  if (v.case === "intValue") return Number(v.value);
  return v.value;
}

function valuesOf(view: SettingsView): SettingValues {
  const byKey = new Map(view.values.map((v) => [v.key, plain(v.value)]));
  return Object.fromEntries(ACCOUNT_DEFS.map((d) => [d.id, valueOf(d, byKey.get(d.id))]));
}

function flag(storage: SettingsStorage | null): { readonly done: () => boolean; readonly mark: () => void } {
  return {
    done: () => {
      try {
        return storage?.getItem(ACCOUNT_SETTINGS_MIGRATED_KEY) === "1";
      } catch {
        return false;
      }
    },
    mark: () => {
      try {
        storage?.setItem(ACCOUNT_SETTINGS_MIGRATED_KEY, "1");
      } catch {
        // 记不下就下次再判断：服务端有了值以后 version > 0，不会重复上传。
      }
    },
  };
}

/** 账号设置；dispose 停止跟踪服务端视图（世界会话结束时调）。 */
export interface ServerAccountSettings extends AccountSettingsStore {
  readonly dispose: () => void;
}

/** 设置窗口用的账号设置：有 pending 时按服务端同步显示（同步中的项带标记），没有时按本地暂存。 */
export interface AccountSettingsStore extends DeviceSettingsStore {
  readonly pending?: () => readonly string[];
}

export function createServerAccountSettings(deps: ServerAccountSettingsDeps): ServerAccountSettings {
  const migrated = flag(deps.storage);
  let shown: { readonly view: SettingsView; readonly values: SettingValues } | null = null;

  const migrate = (view: SettingsView): void => {
    if (migrated.done()) return;
    migrated.mark();
    if (view.version !== 0n) return;
    const local = deps.local.get();
    const changed = ACCOUNT_DEFS.filter((d) => local[d.id] !== undefined && local[d.id] !== d.defaultValue);
    if (changed.length > 0) deps.send({ values: changed.map((d) => wireOf(d, local[d.id] as SettingValue)), resetKeys: [], expectedVersion: 0n });
  };

  const get = (): SettingValues => {
    const view = deps.view();
    if (view === null) return deps.local.get();
    if (shown?.view !== view) shown = { view, values: valuesOf(view) };
    return shown.values;
  };

  // 迁移不依赖界面订阅：创建时就跟踪服务端视图。
  const watch = (): void => {
    const view = deps.view();
    if (view !== null) migrate(view);
  };
  const stop = deps.subscribe(watch);
  watch();

  return {
    dispose: stop,
    pending: deps.pendingKeys,
    get,
    set: (id, value) => {
      const def = ACCOUNT_DEFS.find((d) => d.id === id);
      if (def === undefined || valueOf(def, value) !== value) return;
      const view = deps.view();
      if (view === null) return deps.local.set(id, value);
      deps.send({ values: [wireOf(def, value)], resetKeys: [], expectedVersion: view.version });
    },
    reset: (ids) => {
      const keys = ids.filter((id) => ACCOUNT_DEFS.some((d) => d.id === id));
      const view = deps.view();
      if (keys.length === 0) return;
      if (view === null) return deps.local.reset(keys);
      deps.send({ values: [], resetKeys: keys, expectedVersion: view.version });
    },
    subscribe: (listener) => deps.subscribe(listener),
  };
}
