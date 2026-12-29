import { describe, expect, it } from "vitest";
import { attrRowsOf, identityReader, secondaryGroupsOf } from "./character-stats";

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

// 巡检 2026-12-29（总指挥裁定 7）：服务端 AttributesSync 下发全部属性（02_requirements/05 §2.1），面板把基础六项以外的分进攻、防御、其他三组列出。
describe("二级属性分组", () => {
  it("按进攻、防御、其他分组，组内按固定顺序；单位按 §2.1 的存储（万分比、整数、毫米每秒）；服务端没推的不列", () => {
    const stats = new Map([
      ["ATTACK_SPEED", 500],
      ["FLAT_PEN", 12],
      ["CRIT_RESIST", 300],
      ["TENACITY", 0],
      ["MOVE_SPEED", 4000],
      ["MP_REGEN", 150],
      ["HP_MAX", 720],
    ]);
    expect(secondaryGroupsOf(stats)).toEqual([
      { id: "offense", stats: [{ statId: "ATTACK_SPEED", value: 500, unit: "bps" }, { statId: "FLAT_PEN", value: 12, unit: "flat" }] },
      { id: "defense", stats: [{ statId: "CRIT_RESIST", value: 300, unit: "bps" }, { statId: "TENACITY", value: 0, unit: "bps" }] },
      { id: "other", stats: [{ statId: "MOVE_SPEED", value: 4000, unit: "mm_s" }, { statId: "MP_REGEN", value: 150, unit: "bps" }] },
    ]);
  });

  it("一组都没推就不出这一组", () => {
    expect(secondaryGroupsOf(new Map([["MOVE_SPEED", 4000]]))).toEqual([{ id: "other", stats: [{ statId: "MOVE_SPEED", value: 4000, unit: "mm_s" }] }]);
    expect(secondaryGroupsOf(new Map())).toEqual([]);
  });

  it("身份读取带上二级属性", () => {
    const read = identityReader(() => ({ name: "甲", classId: "jx", realmNode: 1, panelVersion: 1, stats: new Map([["MOVE_SPEED", 4000]]) }));
    expect(read().secondary).toEqual([{ id: "other", stats: [{ statId: "MOVE_SPEED", value: 4000, unit: "mm_s" }] }]);
  });
});
