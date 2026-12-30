import { describe, expect, it } from "vitest";
import { realmLiveReader, type RealmLiveSelf } from "./realm-live";

const cultivation = { current: 1, required: 10, breakthroughReady: false, nodeNameKey: "", breakthroughEnabled: false, nextUnlockIds: [], full: false, nextNode: 4 };
const base: RealmLiveSelf = {
  realmNode: 3,
  cultivation,
  inCombat: false,
  inSafeZone: true,
  lastNodeUp: null,
  manualId: "qmj_sha",
  manuals: [],
  slotUnlockNodes: [1, 1, 3],
  equippedSkillIds: ["qmj_s1", "", ""],
  basicAttackSkillId: "qmj_a0",
  unlockedSkillIds: ["qmj_s1"],
  skills: new Map(),
  cooldowns: new Map(),
  manualSwitch: null,
};

describe("境界窗口的自己状态读取：相关字段不变就返回同一对象（世界每 tick 通知，窗口不跟着重绘）", () => {
  it("修为、节点、战斗与安全区、提升记录变了才换新对象", () => {
    let self: RealmLiveSelf | null = base;
    const read = realmLiveReader(() => self);
    const a = read();
    expect(read()).toBe(a);
    expect(a).toMatchObject({ realmNode: 3, cultivation, inCombat: false, inSafeZone: true, lastNodeUp: null });
    self = { ...self, inCombat: true };
    expect(read()).not.toBe(a);
    self = null;
    expect(read().cultivation).toBeNull();
    expect(read().arts).toBeNull();
  });

  // P2-A09b：功法页要的字段（功法、技能栏、技能、冷却、切换状态）也一起给，字段引用不变就不换对象。
  it("功法页字段：原样带出；引用不变不换对象，技能栏或功法换了才换", () => {
    let self: RealmLiveSelf = base;
    const read = realmLiveReader(() => self);
    const a = read();
    expect(a.arts?.equippedSkillIds).toBe(base.equippedSkillIds);
    expect(a.arts?.manualId).toBe("qmj_sha");
    self = { ...base };
    expect(read()).toBe(a);
    self = { ...base, equippedSkillIds: ["qmj_s1", "qmj_s2", ""] };
    expect(read()).not.toBe(a);
    const b = read();
    self = { ...self, manualId: "qmj_qing" };
    expect(read()).not.toBe(b);
  });
});

// P2-C16 实跑（2026-12-31）：境界窗口在提升之后才打开时，提示里没有属性变化。提升前的面板由状态层记在 lastNodeUp.statsBefore，
// 这里换成属性行给窗口，窗口拿它和当前面板比。
describe("境界窗口的自己状态读取：节点提升前的属性行", () => {
  it("有提升记录时按 statsBefore 给出提升前的属性行；同一次提升返回同一对象", () => {
    const up = { fromNode: 1, toNode: 2, unlockIds: [], nameKey: "", tick: 5, statsBefore: new Map([["HP_MAX", 1200]]) };
    let self: RealmLiveSelf | null = { ...base, lastNodeUp: up };
    const read = realmLiveReader(() => self);
    const a = read();
    expect(a.nodeUpAttrsBefore?.find((r) => r.id === "hp_max")?.effective).toBe(1200);
    self = { ...self, inCombat: true };
    expect(read().nodeUpAttrsBefore).toBe(a.nodeUpAttrsBefore);
  });

  it("没有提升记录时为 null", () => {
    expect(realmLiveReader(() => base)().nodeUpAttrsBefore).toBeNull();
  });
});
