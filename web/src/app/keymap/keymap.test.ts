import { describe, expect, it } from "vitest";
import combat from "../../world/input/combat-config.json";
import panelKeys from "../panels/panel-keys.json";
import { MOVE_KEYS } from "../../world/input/move-input";
import { bindingsFrom, DEFAULT_BINDINGS, isReserved, KEY_ACTIONS, keyLabelOf, rebind, SKILL_ACTIONS } from "./keymap";

// 改键（UI-SET-002，总指挥 2026-12-25：先存本地，标“同步未开放”）：动作 → 物理键码。默认值取现有配置，不另写一份。
describe("默认键位", () => {
  it("与战斗输入、系统窗口配置一致", () => {
    expect(DEFAULT_BINDINGS.attack).toEqual(combat.attackKeys);
    SKILL_ACTIONS.forEach((a, i) => expect(DEFAULT_BINDINGS[a]).toEqual([combat.skillKeys[i]]));
    expect(SKILL_ACTIONS).toHaveLength(combat.skillKeys.length);
    expect(DEFAULT_BINDINGS.recall).toEqual(combat.recallKeys);
    expect(DEFAULT_BINDINGS.cycle_target).toEqual(combat.cycleKeys);
    for (const p of ["map", "bag", "character", "realm", "quest"] as const) expect(DEFAULT_BINDINGS[p]).toEqual(panelKeys[p]);
    expect(KEY_ACTIONS).toHaveLength(Object.keys(DEFAULT_BINDINGS).length);
  });

  it("默认键位互不重复，也不占保留键", () => {
    const all = KEY_ACTIONS.flatMap((a) => DEFAULT_BINDINGS[a]);
    expect(new Set(all).size).toBe(all.length);
    for (const k of all) expect(isReserved(k), k).toBe(false);
  });
});

describe("保留键：移动、Esc、Enter、物品快捷栏的键不能分配", () => {
  it("WASD 与方向键、Esc、Enter、9、0、Q–P 都是保留键；F、G、Z、F1 不是", () => {
    for (const k of [...MOVE_KEYS, "Escape", "Enter", "Digit9", "Digit0", "KeyQ", "KeyP"]) expect(isReserved(k), k).toBe(true);
    for (const k of ["KeyF", "KeyG", "KeyZ", "F1"]) expect(isReserved(k), k).toBe(false);
  });
});

describe("改一个键", () => {
  it("没人用的键：直接换上，这个动作只留新键", () => {
    const r = rebind(DEFAULT_BINDINGS, "attack", "KeyV");
    expect(r).toMatchObject({ ok: true, swapped: null });
    if (!r.ok) return;
    expect(r.bindings.attack).toEqual(["KeyV"]);
    expect(DEFAULT_BINDINGS.attack).toEqual(combat.attackKeys);
  });

  it("别的动作在用的键：两个动作交换键位，谁也不会变成没有键（关键键不可删除）", () => {
    const r = rebind(DEFAULT_BINDINGS, "skill_1", "Digit2");
    expect(r).toMatchObject({ ok: true, swapped: "skill_2" });
    if (!r.ok) return;
    expect(r.bindings.skill_1).toEqual(["Digit2"]);
    expect(r.bindings.skill_2).toEqual(["Digit1"]);
  });

  it("保留键、不认识的键被拒，键位不变", () => {
    expect(rebind(DEFAULT_BINDINGS, "attack", "KeyW")).toEqual({ ok: false, reason: "reserved" });
    expect(rebind(DEFAULT_BINDINGS, "attack", "ShiftLeft")).toEqual({ ok: false, reason: "invalid" });
  });

  it("换成自己已有的键：不变", () => {
    const r = rebind(DEFAULT_BINDINGS, "recall", "KeyH");
    expect(r).toMatchObject({ ok: true, swapped: null });
    if (r.ok) expect(r.bindings).toEqual(DEFAULT_BINDINGS);
  });
});

describe("读存下的键位", () => {
  it("只覆盖存了的动作，其余取默认", () => {
    expect(bindingsFrom({ attack: ["KeyV"] })).toEqual({ ...DEFAULT_BINDINGS, attack: ["KeyV"] });
  });

  it("内容不合法（不是对象、键码不认识、占保留键、两个动作抢同一个键）时整体退回默认", () => {
    expect(bindingsFrom(null)).toEqual(DEFAULT_BINDINGS);
    expect(bindingsFrom({ attack: ["KeyW"] })).toEqual(DEFAULT_BINDINGS);
    expect(bindingsFrom({ attack: "KeyF" })).toEqual(DEFAULT_BINDINGS);
    expect(bindingsFrom({ attack: ["KeyF"], recall: ["KeyF"] })).toEqual(DEFAULT_BINDINGS);
    expect(bindingsFrom({ attack: [] })).toEqual(DEFAULT_BINDINGS);
  });
});

describe("键帽文字", () => {
  it("取动作的第一个键", () => {
    expect(keyLabelOf(DEFAULT_BINDINGS, "attack")).toBe("Space");
    expect(keyLabelOf(DEFAULT_BINDINGS, "skill_3")).toBe("3");
    expect(keyLabelOf({ ...DEFAULT_BINDINGS, map: ["F2"] }, "map")).toBe("F2");
  });
});
