import { describe, expect, it } from "vitest";
import { MonsterRank } from "../gen/shj/v1/world_pb";
import { DANGER_PROMPT_MIN_WINDUP_MS, dangerPromptOf, drawsGroundTelegraph, GROUND_MIN_WINDUP_MS, promptWorthy, type DangerSource } from "./danger-prompt";

const SELF = 1n;
// 以 (0,0) 为中心、边长 4 米的方形范围。
const SQUARE = { closed: true, points: [{ x: -2, y: -2 }, { x: 2, y: -2 }, { x: 2, y: 2 }, { x: -2, y: 2 }] };
const src = (over: Partial<DangerSource>): DangerSource => ({ hostile: true, worthy: true, geometry: SQUARE, targetId: 0n, remainingMs: 800, ...over });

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

describe("中央提示只给重的（总指挥 2026-12-25：普通怪的普通技能只画地面预警）", () => {
  const NORMAL = MonsterRank.NORMAL_MELEE;
  it("普通怪、短前摇、不带重型标记：不弹", () => {
    expect(promptWorthy({ heavy: false, windupMs: 600, casterRank: NORMAL })).toBe(false);
  });
  it("带重型标记：弹", () => {
    expect(promptWorthy({ heavy: true, windupMs: 300, casterRank: NORMAL })).toBe(true);
  });
  it("前摇达到门槛（客户端配置，800 毫秒）：弹；差 1 毫秒不弹", () => {
    expect(promptWorthy({ heavy: false, windupMs: DANGER_PROMPT_MIN_WINDUP_MS, casterRank: NORMAL })).toBe(true);
    expect(promptWorthy({ heavy: false, windupMs: DANGER_PROMPT_MIN_WINDUP_MS - 1, casterRank: NORMAL })).toBe(false);
    expect(DANGER_PROMPT_MIN_WINDUP_MS).toBe(800);
  });
  // 总指挥 2026-12-26 E01 裁定①：中央提示不看怪物品阶，替代 12-25 的“精英、首领一律弹”。
  it("不看品阶：精英、首领的短前摇非重型技能也不弹", () => {
    for (const r of [MonsterRank.ELITE, MonsterRank.CAVE_BOSS, MonsterRank.REGION_BOSS, MonsterRank.RARE, MonsterRank.NORMAL_HEAVY, MonsterRank.UNSPECIFIED]) expect(promptWorthy({ heavy: false, windupMs: 300, casterRank: r })).toBe(false);
  });
  it("不够重的预警即使站在里面也不提示", () => {
    expect(dangerPromptOf([src({ worthy: false })], SELF, { x: 0, y: 0 })).toBeNull();
  });
});

// 总指挥 2026-12-26 手感裁定⑧，E01 裁定①修订：怪物前摇短于门槛（render-config telegraph.groundMinWindupMs，400 毫秒）的非重型技能不画地面红圈，
// 只在怪身上做出手闪；首领的技能与重型技能一律画；精英、稀有按普通怪处理；自己与玩家的预警照常画。客户端显示层规则，服务端数据不动。
describe("地面预警画不画", () => {
  const base = { heavy: false, windupMs: 200, casterRank: MonsterRank.NORMAL_MELEE, hostile: true };

  it("普通怪的短前摇普攻不画；前摇到门槛就画", () => {
    expect(GROUND_MIN_WINDUP_MS).toBe(400);
    expect(drawsGroundTelegraph(base)).toBe(false);
    expect(drawsGroundTelegraph({ ...base, casterRank: MonsterRank.NORMAL_RANGED })).toBe(false);
    expect(drawsGroundTelegraph({ ...base, windupMs: GROUND_MIN_WINDUP_MS })).toBe(true);
  });

  it("精英、稀有按普通怪；首领与重型一律画；玩家（不是怪）照常画", () => {
    expect(drawsGroundTelegraph({ ...base, casterRank: MonsterRank.ELITE })).toBe(false);
    expect(drawsGroundTelegraph({ ...base, casterRank: MonsterRank.RARE })).toBe(false);
    expect(drawsGroundTelegraph({ ...base, casterRank: MonsterRank.ELITE, windupMs: GROUND_MIN_WINDUP_MS })).toBe(true);
    for (const r of [MonsterRank.CAVE_BOSS, MonsterRank.REGION_BOSS, MonsterRank.TEAM_BOSS]) expect(drawsGroundTelegraph({ ...base, casterRank: r })).toBe(true);
    expect(drawsGroundTelegraph({ ...base, heavy: true })).toBe(true);
    expect(drawsGroundTelegraph({ ...base, casterRank: MonsterRank.UNSPECIFIED })).toBe(true);
    expect(drawsGroundTelegraph({ ...base, hostile: false })).toBe(true);
  });
});
