import { describe, expect, it } from "vitest";
import config from "../render-config.json";
import { keepOpaque, occludersOf, occlusionAlpha, type KeepFacts, type OccluderBox } from "./occlusion";

const HUMAN = { halfWidthPx: 17, heightPx: 64 };
const self: OccluderBox = { id: "self", x: 20, y: 20, ...HUMAN };

describe("遮挡半透明：挡住自己的、画在自己前面的大物体变半透明（只是画面）", () => {
  it("脚底更靠近镜头、屏幕包围框与自己相交的才算", () => {
    const big = { halfWidthPx: 60, heightPx: 150 };
    const front: OccluderBox = { id: "front", x: 19, y: 19.5, ...big };
    const behind: OccluderBox = { id: "behind", x: 21, y: 21, ...big };
    const aside: OccluderBox = { id: "aside", x: 16, y: 23, ...HUMAN };
    expect([...occludersOf(self, [front, behind, aside], 8)]).toEqual(["front"]);
  });

  // 总指挥 2026-12-30：怪物彼此叠在一起时不淡化，只有挡住自己角色的才淡化。
  it("两只怪互相遮挡、都没挡住自己：都不淡化", () => {
    const big = { halfWidthPx: 60, heightPx: 150 };
    const a: OccluderBox = { id: "a", x: 24, y: 26, ...big };
    const b: OccluderBox = { id: "b", x: 24.5, y: 26.5, ...big };
    expect(occludersOf(self, [a, b], 8).size).toBe(0);
  });

  it("矮的东西在前面但够不着自己的身体：不算", () => {
    const stump: OccluderBox = { id: "stump", x: 18, y: 18, halfWidthPx: 20, heightPx: 10 };
    expect(occludersOf(self, [stump], 8).size).toBe(0);
  });

  it("离自己超过 nearM 米的不检查（每帧只看身边少量对象）", () => {
    const tall: OccluderBox = { id: "tower", x: 5, y: 5, halfWidthPx: 200, heightPx: 2000 };
    expect(occludersOf(self, [tall], 8).size).toBe(0);
    expect(occludersOf(self, [tall], 30).has("tower")).toBe(true);
  });

  it("透明度取配置，不挡时为 1", () => {
    expect(occlusionAlpha(true)).toBe(config.occlusion.alpha);
    expect(occlusionAlpha(false)).toBe(1);
    expect(config.occlusion.alpha).toBeGreaterThan(0);
    expect(config.occlusion.alpha).toBeLessThan(1);
    // 总指挥 2026-12-30：0.45 太虚，像鬼影；改为约 0.6。
    expect(config.occlusion.alpha).toBeCloseTo(0.6, 5);
  });
});

// 总指挥 2026-12-29：当前目标、正在打你的敌人、3 米内的敌对怪物挡住自己时不淡化（改给自己画描边）；摆件照旧淡化。
describe("哪些遮挡单位不淡化", () => {
  const base: KeepFacts = { isTarget: false, hostileMonster: false, distM: 10, attackedMeAtMs: null };
  const near = config.occlusion.keepHostileM;
  it("当前目标不淡化，不论敌我与距离", () => {
    expect(keepOpaque({ ...base, isTarget: true }, 0)).toBe(true);
  });
  it("敌对怪物在 keepHostileM 米内不淡化，外面照旧淡化；非敌对的近身单位照旧淡化", () => {
    expect(keepOpaque({ ...base, hostileMonster: true, distM: near }, 0)).toBe(true);
    expect(keepOpaque({ ...base, hostileMonster: true, distM: near + 0.5 }, 0)).toBe(false);
    expect(keepOpaque({ ...base, distM: 1 }, 0)).toBe(false);
  });
  it("最近 attackerMs 毫秒内打过自己的不淡化，过了就照旧", () => {
    const ms = config.occlusion.attackerMs;
    expect(keepOpaque({ ...base, attackedMeAtMs: 1000 }, 1000 + ms)).toBe(true);
    expect(keepOpaque({ ...base, attackedMeAtMs: 1000 }, 1001 + ms)).toBe(false);
  });
});
