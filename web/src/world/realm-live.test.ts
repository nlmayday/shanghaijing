import { describe, expect, it } from "vitest";
import type { RealmLive } from "../app/panels/realm/ConnectedRealmWindow";
import { realmLiveReader } from "./realm-live";


describe("境界窗口的自己状态读取：相关字段不变就返回同一对象（世界每 tick 通知，窗口不跟着重绘）", () => {
  it("修为、节点、战斗与安全区、提升记录变了才换新对象", () => {
    const cultivation = { current: 1, required: 10, breakthroughReady: false, nodeNameKey: "", breakthroughEnabled: false, nextUnlockIds: [], full: false };
    let self: RealmLive | null = { realmNode: 3, cultivation, inCombat: false, inSafeZone: true, lastNodeUp: null };
    const read = realmLiveReader(() => self);
    const a = read();
    expect(read()).toBe(a);
    expect(a).toEqual({ realmNode: 3, cultivation, inCombat: false, inSafeZone: true, lastNodeUp: null });
    self = { ...self, inCombat: true };
    expect(read()).not.toBe(a);
    self = null;
    expect(read().cultivation).toBeNull();
  });
});
