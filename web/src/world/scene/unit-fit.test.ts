import { describe, expect, it } from "vitest";
import config from "../render-config.json";
import type { SpriteFile } from "../sprites/flare-sprite";
import { atlasScaleFor, bodyHeightPx, referenceFootPx, spriteScaleFor, stakeShape, unitFitOf } from "./unit-fit";

const DUMMY = "MON_TESTDUMMY_DEFAULT_SPRITE_V001";
const HUMAN_PX = 1.75 * config.metreHeightPx;

describe("单位画面尺寸按资源 ID 配置（练功木桩不再是比人高的大石柱）", () => {
  it("木桩配了目标高度与程序化木桩占位", () => {
    const fit = unitFitOf(DUMMY);
    expect(fit?.heightM).toBeCloseTo(1.2, 9);
    expect(fit?.draw).toBe("stake");
  });

  it("没配的资源用 Flare 通用缩放", () => {
    expect(unitFitOf("MON_M101_DEFAULT_SPRITE_V001")).toBeNull();
    expect(spriteScaleFor("MON_M101_DEFAULT_SPRITE_V001", 246)).toBe(config.flareSpriteScale);
  });

  it("配了高度的精灵按参考帧脚底以上像素缩放到目标高度", () => {
    // Flare boulder 站立帧脚底以上约 246 像素
    const s = spriteScaleFor(DUMMY, 246);
    expect(246 * s).toBeCloseTo(1.2 * config.metreHeightPx, 6);
  });

  it("参考帧：站立动作第 0 帧面向镜头的那一格的锚点 y", () => {
    const frame = [0, 0, 10, 10, 5, 0] as const;
    const facing = [0, 0, 242, 300, 108, 246] as const;
    const file: SpriteFile = { images: ["a"], actions: { stance: { image: 0, durationMs: 100, loop: "looped", frames: [[frame, frame, frame, frame, frame, frame, facing, frame]] } } };
    expect(referenceFootPx(file)).toBe(246);
  });

  it("头顶内容与遮挡包围框的高度：单层且配了高度的用目标高度，否则按人高", () => {
    expect(bodyHeightPx([DUMMY])).toBeCloseTo(1.2 * config.metreHeightPx, 6);
    expect(bodyHeightPx(["MON_M101_DEFAULT_SPRITE_V001"])).toBeCloseTo(HUMAN_PX, 6);
    expect(bodyHeightPx([])).toBeCloseTo(HUMAN_PX, 6);
  });

  it("程序化木桩：高度等于目标高度，宽度来自配置半径", () => {
    const s = stakeShape(1.2);
    expect(s.heightPx).toBeCloseTo(1.2 * config.metreHeightPx, 6);
    expect(s.halfWidthPx).toBeGreaterThan(0);
    expect(s.halfWidthPx).toBeLessThan(s.heightPx);
    expect(s.topRyPx).toBeCloseTo(s.halfWidthPx / 2, 6);
  });
});

// 总指挥 2026-12-29：首领个头按资源 ID 放大（只改外观，判定半径不变）。九尾狐王 1.4 倍、洞天首领 M107 1.15 倍。
describe("序列帧图集的显示倍率 displayMul", () => {
  it("配了 displayMul 的资源在帧表 scale 上乘它", () => {
    expect(atlasScaleFor("MON_M108_DEFAULT_SPRITE_V001", 1)).toBeCloseTo(1.4);
    expect(atlasScaleFor("MON_M107_DEFAULT_SPRITE_V001", 1)).toBeCloseTo(1.15);
    expect(atlasScaleFor("MON_M108_DEFAULT_SPRITE_V001", 0.5)).toBeCloseTo(0.7);
    // 水魅只有主角一半高，放大到约主角 0.75 高（总指挥 2026-12-30）。
    expect(atlasScaleFor("MON_M201_DEFAULT_SPRITE_V001", 0.5)).toBeCloseTo(0.7);
  });
  it("没配的资源照帧表 scale", () => {
    expect(atlasScaleFor("MON_M103_DEFAULT_SPRITE_V001", 1)).toBe(1);
    expect(atlasScaleFor(null, 0.8)).toBe(0.8);
  });
});
