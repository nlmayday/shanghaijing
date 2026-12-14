import { describe, expect, it } from "vitest";
import { attrRowsOf, identityReader } from "./character-stats";

describe("角色面板属性取自 AttributesSync（B07 穿脱后推送）", () => {
  it("按面板顺序列出生命、灵力、攻击（区间）、防御、暴击率、暴击伤害；数值是服务端原值", () => {
    const stats = new Map([
      ["HP_MAX", 720],
      ["MP_MAX", 90],
      ["ATK_MIN", 42],
      ["ATK_MAX", 52],
      ["DEF", 11],
      ["CRIT_CHANCE", 500],
      ["CRIT_MULT", 15000],
      ["MOVE_SPEED", 4000],
    ]);
    expect(attrRowsOf(stats)).toEqual([
      { id: "hp_max", effective: 720, cap: null, overflow: 0, unit: "flat" },
      { id: "mp_max", effective: 90, cap: null, overflow: 0, unit: "flat" },
      { id: "attack", effective: 42, max: 52, cap: null, overflow: 0, unit: "flat" },
      { id: "defense", effective: 11, cap: null, overflow: 0, unit: "flat" },
      { id: "crit_rate", effective: 500, cap: null, overflow: 0, unit: "bps" },
      { id: "crit_damage", effective: 15000, cap: null, overflow: 0, unit: "bps" },
    ]);
  });

  it("服务端没推的属性不列；攻击只有一端时不显示区间", () => {
    expect(attrRowsOf(new Map([["ATK_MIN", 29]]))).toEqual([{ id: "attack", effective: 29, cap: null, overflow: 0, unit: "flat" }]);
    expect(attrRowsOf(new Map())).toEqual([]);
  });
});

describe("角色身份读取：只在面板版本、名字、门派、境界变化时换新对象（世界每 tick 通知，窗口不跟着重绘）", () => {
  it("同一面板版本返回同一个对象；AttributesSync 推了新版本才换，并带上新属性", () => {
    let self: { name: string; classId: string; realmNode: number; panelVersion: number; stats: Map<string, number> } | null = { name: "甲", classId: "jx", realmNode: 1, panelVersion: 3, stats: new Map([["ATK_MIN", 29], ["ATK_MAX", 37]]) };
    const read = identityReader(() => self);
    const a = read();
    expect(read()).toBe(a);
    expect(a.attrs.find((r) => r.id === "attack")).toMatchObject({ effective: 29, max: 37 });
    self = { ...self, panelVersion: 4, stats: new Map([["ATK_MIN", 42], ["ATK_MAX", 52]]) };
    const b = read();
    expect(b).not.toBe(a);
    expect(b.attrs.find((r) => r.id === "attack")).toMatchObject({ effective: 42, max: 52 });
    self = null;
    expect(read().attrs).toEqual([]);
  });
});
