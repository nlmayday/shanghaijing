import { describe, expect, it, vi } from "vitest";
import { defaultValues } from "./settings-model";
import { ACCOUNT_LOCAL_SETTINGS_KEY, createDeviceSettingsStore, createLocalAccountSettingsStore, DEVICE_SETTINGS_KEY, type SettingsStorage } from "./settings-store";

const memoryStorage = (): SettingsStorage & { readonly data: Map<string, string> } => {
  const data = new Map<string, string>();
  return { data, getItem: (k) => data.get(k) ?? null, setItem: (k, v) => void data.set(k, v) };
};

const broken: SettingsStorage = {
  getItem: () => {
    throw new Error("blocked");
  },
  setItem: () => {
    throw new Error("blocked");
  },
};

describe("仅本设备的设置写本地存储（照 quest-seen 的写法）", () => {
  it("没有存过：全是默认值", () => {
    const store = createDeviceSettingsStore(memoryStorage());
    expect(store.get()["quality"]).toBe(defaultValues()["quality"]);
  });

  it("改一项写进本地存储，下次打开仍是改过的值", () => {
    const storage = memoryStorage();
    createDeviceSettingsStore(storage).set("quality", "low");
    expect(storage.data.get(DEVICE_SETTINGS_KEY)).toContain("low");
    expect(createDeviceSettingsStore(storage).get()["quality"]).toBe("low");
  });

  it("账号同步的项不写本地存储", () => {
    const storage = memoryStorage();
    const store = createDeviceSettingsStore(storage);
    store.set("auto_attack", false);
    expect(store.get()["auto_attack"]).toBeUndefined();
    expect(storage.data.get(DEVICE_SETTINGS_KEY) ?? "").not.toContain("auto_attack");
  });

  it("存储内容损坏或取值不合法：退回默认值，不报错", () => {
    const storage = memoryStorage();
    storage.data.set(DEVICE_SETTINGS_KEY, "{not json");
    expect(createDeviceSettingsStore(storage).get()["quality"]).toBe("high");
    storage.data.set(DEVICE_SETTINGS_KEY, JSON.stringify({ quality: "ultra", vol_master: 40, vol_music: "loud" }));
    const s = createDeviceSettingsStore(storage).get();
    expect(s["quality"]).toBe("high");
    expect(s["vol_master"]).toBe(40);
    expect(s["vol_music"]).toBe(defaultValues()["vol_music"]);
  });

  it("存储不可用（访问即抛错）：退回内存，界面照常工作", () => {
    const store = createDeviceSettingsStore(broken);
    expect(() => store.set("quality", "low")).not.toThrow();
    expect(store.get()["quality"]).toBe("low");
    expect(createDeviceSettingsStore(null).get()["quality"]).toBe("high");
  });

  it("恢复默认只重置给出的项，并通知订阅者", () => {
    const store = createDeviceSettingsStore(memoryStorage());
    const listener = vi.fn();
    store.subscribe(listener);
    store.set("quality", "low");
    store.set("vol_master", 10);
    store.reset(["quality"]);
    expect(store.get()["quality"]).toBe("high");
    expect(store.get()["vol_master"]).toBe(10);
    expect(listener).toHaveBeenCalledTimes(3);
  });
});

// P2-C11 世界接线（总指挥 2026-12-02）：账号设置合同落地前，账号项暂存本地（另一个键），行上标“同步即将开放”。
describe("账号项暂存本地", () => {
  it("只含账号项，默认值取设置清单；与设备项分键存", () => {
    const storage = memoryStorage();
    const store = createLocalAccountSettingsStore(storage);
    expect(store.get()["auto_attack"]).toBe(defaultValues()["auto_attack"]);
    expect(store.get()["quality"]).toBeUndefined();
    store.set("auto_attack", false);
    store.set("quality", "low");
    const saved = Object.keys(JSON.parse(storage.data.get(ACCOUNT_LOCAL_SETTINGS_KEY) ?? "{}") as object);
    expect(saved).toContain("auto_attack");
    expect(saved).not.toContain("quality");
    expect(storage.data.has(DEVICE_SETTINGS_KEY)).toBe(false);
    expect(createLocalAccountSettingsStore(storage).get()["auto_attack"]).toBe(false);
  });

  it("恢复默认只重置给出的项", () => {
    const store = createLocalAccountSettingsStore(memoryStorage());
    store.set("auto_attack", false);
    store.set("click_move", false);
    store.reset(["auto_attack"]);
    expect(store.get()["auto_attack"]).toBe(true);
    expect(store.get()["click_move"]).toBe(false);
  });
});
