import { describe, expect, it } from "vitest";
import { worldToScreen } from "../projection";
import { limitFilter, veilRings } from "./limit-filter";
import { visibleGroundLoot, type GroundLoot } from "./loot-labels";

// 大屏规则（用户 2026-12-02）：比 1920×1080 大的窗口，人物与场景不放大；1920×1080 视野以外画遮罩，
// 遮罩区里其他玩家、怪物、掉落、名字条一律不画（渲染层按“是否在上限框内”过滤，不只盖半透明）。
const CAM = { x: 100, y: 100 };
/** 屏幕正右方 d 米（x 加 d/√2、y 减 d/√2）。 */
const east = (d: number): { x: number; y: number } => ({ x: CAM.x + d / Math.SQRT2, y: CAM.y - d / Math.SQRT2 });
const screenOf = (p: { x: number; y: number }): { sx: number; sy: number } => worldToScreen(p);

const NOW = 1_000;
const drop = (dropId: string, p: { x: number; y: number }): GroundLoot => ({
  dropId,
  name: dropId,
  quality: "ling",
  category: "equipment",
  count: 1,
  bound: false,
  owner: "self",
  protectUntilMs: NOW + 1,
  expiresAtMs: NOW + 90_000,
  highValue: false,
  riskSoul: false,
  xM: p.x,
  yM: p.y,
});

describe.each([
  [2560, 1440],
  [3440, 1440],
  [5120, 1440],
] as const)("%i×%i：上限框外的实体不渲染，框内照常", (w, h) => {
  const inside = limitFilter(screenOf(CAM), w, h);

  it("屏幕正右方 15 米（框内）的怪与玩家照常画，30 米（框外、窗口内）的不画；正下方同理", () => {
    expect(inside(screenOf(east(15)))).toBe(true);
    expect(inside(screenOf(east(30)))).toBe(false);
    const below = (d: number): { x: number; y: number } => ({ x: CAM.x - d / Math.SQRT2, y: CAM.y - d / Math.SQRT2 });
    expect(inside(screenOf(below(20)))).toBe(true);
    expect(inside(screenOf(below(30)))).toBe(false);
  });

  it("掉落（光柱与名字标签）按同一个框过滤", () => {
    const shown = visibleGroundLoot([drop("in", east(10)), drop("out", east(30))], NOW, inside);
    expect(shown.map((d) => d.dropId)).toEqual(["in"]);
  });
});

describe("1920×1080 与 1280×720：没有上限框外的区域，画面里的实体都画", () => {
  it.each([
    [1920, 1080, 21],
    [1280, 720, 14],
  ] as const)("%i×%i：靠近窗口边（%i 米）的实体照常画", (w, h, d) => {
    const inside = limitFilter(screenOf(CAM), w, h);
    expect(inside(screenOf(east(d)))).toBe(true);
    expect(veilRings(w, h)).toEqual([]);
  });
});

describe("遮罩：从上限框边缘向外渐暗", () => {
  it("2560×1440 下遮罩环由内向外透明度递增，最外一圈到配置的最大值，内缘就是上限框", () => {
    const rings = veilRings(2560, 1440);
    expect(rings.length).toBeGreaterThan(1);
    expect(rings[0]?.inner).toEqual({ x: 320, y: 180, w: 1920, h: 1080 });
    for (let i = 1; i < rings.length - 1; i += 1) expect(rings[i]!.alpha).toBeGreaterThan(rings[i - 1]!.alpha);
    const last = rings[rings.length - 1]!;
    expect(last.outer).toEqual({ x: 0, y: 0, w: 2560, h: 1440 });
  });
});
