// P2-C14（总指挥 2026-12-26）：精英点、妖王场地、区域出口的地面圈不能抢怪物和技能预警的视觉——
// 圈内淡色低于预警起始填充的一半，外沿不透明度与线宽都明显低于预警线。
import { describe, expect, it } from "vitest";
import config from "../render-config.json";

describe("地点圈亮度低于技能预警", () => {
  const t = config.telegraph;
  it.each(Object.entries(config.sites))("%s", (_kind, s) => {
    expect(s.fillAlpha).toBeLessThanOrEqual(t.fillAlphaStart / 2);
    expect(s.strokeAlpha).toBeLessThanOrEqual(t.hatchAlpha * 0.75);
    expect(s.strokePx).toBeLessThan(t.lineWidthPx);
  });
});
