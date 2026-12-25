import { describe, expect, it } from "vitest";
import { dangerPromptOf, type DangerSource } from "./danger-prompt";

const SELF = 1n;
// 以 (0,0) 为中心、边长 4 米的方形范围。
const SQUARE = { closed: true, points: [{ x: -2, y: -2 }, { x: 2, y: -2 }, { x: 2, y: 2 }, { x: -2, y: 2 }] };
const src = (over: Partial<DangerSource>): DangerSource => ({ hostile: true, geometry: SQUARE, targetId: 0n, remainingMs: 800, ...over });

describe("预警与关键提示（UI-HUD-005）：站在敌方预警里或被敌方单体技能锁定时提示", () => {
  it("站在敌方范围预警里：提示躲开，带剩余时间", () => {
    expect(dangerPromptOf([src({})], SELF, { x: 1, y: 1 })).toEqual({ kind: "area", remainingMs: 800 });
  });
  it("在范围外、或是自己的预警：不提示", () => {
    expect(dangerPromptOf([src({})], SELF, { x: 3, y: 0 })).toBeNull();
    expect(dangerPromptOf([src({ hostile: false })], SELF, { x: 0, y: 0 })).toBeNull();
  });
  it("敌方单体技能的目标是自己：提示被锁定（不看位置）", () => {
    expect(dangerPromptOf([src({ geometry: null, targetId: SELF })], SELF, { x: 50, y: 50 })).toEqual({ kind: "targeted", remainingMs: 800 });
  });
  it("同时有几个：取最快落下的那个", () => {
    const got = dangerPromptOf([src({ remainingMs: 900 }), src({ geometry: null, targetId: SELF, remainingMs: 300 })], SELF, { x: 0, y: 0 });
    expect(got).toEqual({ kind: "targeted", remainingMs: 300 });
  });
  it("开放折线（不是封闭范围）不算站在里面", () => {
    expect(dangerPromptOf([src({ geometry: { ...SQUARE, closed: false } })], SELF, { x: 0, y: 0 })).toBeNull();
  });
});
