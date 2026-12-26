// P2-C11 / P2-B16：账号同步类设置以服务端 SettingsView 为准，改动发 SettingsWrite（带期望版本），不在本地先改。
// 迁移（总指挥 2026-12-26）：服务端从未写过（version 0）时，把本地暂存里调过的值写上去一次；服务端已有值以服务端为准。
import { create } from "@bufbuild/protobuf";
import { describe, expect, it, vi } from "vitest";
import { SettingsViewSchema, type SettingsView } from "../../../gen/shj/v1/asset_pb";
import { createServerAccountSettings, type AccountSettingsWrite } from "./server-account-settings";
import { ACCOUNT_LOCAL_SETTINGS_KEY, createLocalAccountSettingsStore, type SettingsStorage } from "./settings-store";
import { defaultValues } from "./settings-model";

function memory(init: Record<string, string> = {}): SettingsStorage & { readonly data: Map<string, string> } {
  const data = new Map(Object.entries(init));
  return { data, getItem: (k) => data.get(k) ?? null, setItem: (k, v) => void data.set(k, v) };
}

function harness(storage = memory()) {
  let view: SettingsView | null = null;
  const listeners = new Set<() => void>();
  const writes: AccountSettingsWrite[] = [];
  const store = createServerAccountSettings({
    view: () => view,
    subscribe: (l) => {
      listeners.add(l);
      return () => listeners.delete(l);
    },
    send: (w) => void writes.push(w),
    local: createLocalAccountSettingsStore(storage),
    storage,
    pendingKeys: () => [],
  });
  const push = (v: SettingsView): void => {
    view = v;
    listeners.forEach((l) => l());
  };
  return { store, push, writes, storage };
}

const DEFAULTS = defaultValues();
type Wire = { readonly key: string; readonly value: { readonly case: "boolValue"; readonly value: boolean } | { readonly case: "stringValue"; readonly value: string } };
const view = (version: bigint, values: readonly Wire[] = []): SettingsView => create(SettingsViewSchema, { version, values: values.map((v) => ({ ...v })) });
const boolValue = (key: string, b: boolean) => ({ key, value: { case: "boolValue" as const, value: b } });
const stringValue = (key: string, s: string) => ({ key, value: { case: "stringValue" as const, value: s } });

describe("账号设置：服务端视图为准", () => {
  it("视图未到时读本地暂存；到了以后读服务端，缺的键与非法值退回默认", () => {
    const { store, push } = harness(memory({ [ACCOUNT_LOCAL_SETTINGS_KEY]: JSON.stringify({ auto_attack: false }) }));
    expect(store.get()["auto_attack"]).toBe(false);
    push(view(3n, [boolValue("click_move", false), stringValue("auto_pickup_min_quality", "nope")]));
    expect(store.get()["click_move"]).toBe(false);
    expect(store.get()["auto_attack"]).toBe(DEFAULTS["auto_attack"]);
    expect(store.get()["auto_pickup_min_quality"]).toBe(DEFAULTS["auto_pickup_min_quality"]);
  });

  it("同一份视图 get 返回同一个对象（useSyncExternalStore 要求快照稳定）", () => {
    const { store, push } = harness();
    push(view(1n));
    expect(store.get()).toBe(store.get());
  });

  it("改一项：发 SettingsWrite（按类型填值，带视图版本），本地显示不变，等服务端视图", () => {
    const { store, push, writes } = harness();
    push(view(5n));
    store.set("auto_attack", false);
    store.set("auto_pickup_min_quality", "ling");
    expect(writes).toEqual([
      { values: [boolValue("auto_attack", false)], resetKeys: [], expectedVersion: 5n },
      { values: [stringValue("auto_pickup_min_quality", "ling")], resetKeys: [], expectedVersion: 5n },
    ]);
    expect(store.get()["auto_attack"]).toBe(DEFAULTS["auto_attack"]);
  });

  it("非法值与非账号项不发", () => {
    const { store, push, writes } = harness();
    push(view(1n));
    store.set("auto_pickup_min_quality", "nope");
    store.set("vol_master", 10);
    expect(writes).toEqual([]);
  });

  it("恢复默认：发 reset_keys（只列账号项）", () => {
    const { store, push, writes } = harness();
    push(view(2n));
    store.reset(["auto_attack", "vol_master", "click_move"]);
    expect(writes).toEqual([{ values: [], resetKeys: ["auto_attack", "click_move"], expectedVersion: 2n }]);
  });

  it("视图未到时的改动先存本地（之后按迁移规则上传）", () => {
    const { store, writes, storage } = harness();
    store.set("auto_attack", false);
    expect(writes).toEqual([]);
    expect(JSON.parse(storage.data.get(ACCOUNT_LOCAL_SETTINGS_KEY) ?? "{}")["auto_attack"]).toBe(false);
  });
});

describe("账号设置：本地暂存迁移到服务端（一次）", () => {
  it("服务端从未写过（version 0）：把本地调过的值（与默认不同的）写上去一次", () => {
    const { push, writes } = harness(memory({ [ACCOUNT_LOCAL_SETTINGS_KEY]: JSON.stringify({ auto_attack: false, click_move: DEFAULTS["click_move"] }) }));
    push(view(0n));
    expect(writes).toEqual([{ values: [boolValue("auto_attack", false)], resetKeys: [], expectedVersion: 0n }]);
    push(view(0n));
    expect(writes).toHaveLength(1);
  });

  it("服务端已有值（version > 0）：以服务端为准，不上传，之后也不再迁移", () => {
    const storage = memory({ [ACCOUNT_LOCAL_SETTINGS_KEY]: JSON.stringify({ auto_attack: false }) });
    const first = harness(storage);
    first.push(view(4n));
    expect(first.writes).toEqual([]);
    const again = harness(storage);
    again.push(view(0n));
    expect(again.writes).toEqual([]);
  });

  it("本地全是默认值：不上传", () => {
    const { push, writes } = harness();
    push(view(0n));
    expect(writes).toEqual([]);
  });

  it("旧版本地键名（auto_pick 系列）按新键读出并迁移", () => {
    const old = { auto_pick: !DEFAULTS["auto_pickup_enabled"], auto_pick_soul: !DEFAULTS["auto_pickup_soul"], auto_pick_min_quality: "xian" };
    const { store, push, writes } = harness(memory({ [ACCOUNT_LOCAL_SETTINGS_KEY]: JSON.stringify(old) }));
    expect(store.get()["auto_pickup_enabled"]).toBe(old.auto_pick);
    push(view(0n));
    expect(writes[0]?.values).toEqual([
      boolValue("auto_pickup_enabled", old.auto_pick),
      boolValue("auto_pickup_soul", old.auto_pick_soul),
      stringValue("auto_pickup_min_quality", "xian"),
    ]);
  });
});

describe("账号设置：订阅", () => {
  it("服务端视图变化时通知订阅者", () => {
    const { store, push } = harness();
    const l = vi.fn();
    store.subscribe(l);
    push(view(1n));
    expect(l).toHaveBeenCalled();
  });
});
