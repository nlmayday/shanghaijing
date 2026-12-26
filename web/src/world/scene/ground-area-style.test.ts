// C12 客户端预备（总指挥 2026-12-26）：持续地面区域按敌我着色。颜色取敌我关系色（tokens 的 --rel-*），
// 敌方区域再叠斜纹（不只靠颜色）；区域留在地上时间长，整体比技能预警淡，不抢预警。
import { describe, expect, it } from "vitest";
import config from "../render-config.json";
import { areaStyle, readAreaPalette, type AreaPalette } from "./ground-area-style";

const PALETTE: AreaPalette = { hostile: 0xff8a3c, friendly: 0x6ad48a, neutral: 0xe6e0d0 };

describe("持续地面区域的样式", () => {
  it("颜色取敌我关系色：敌方 --rel-enemy、友方 --rel-party、中立 --rel-neutral", () => {
    const css: Record<string, string> = { "--rel-enemy": "#ff8a3c", "--rel-party": "#6ad48a", "--rel-neutral": "#e6e0d0" };
    expect(readAreaPalette((n) => css[n] ?? "")).toEqual(PALETTE);
  });

  it("敌方：敌方色加斜纹；友方：友方色不加斜纹；中立与未知：中立色", () => {
    expect(areaStyle("hostile", PALETTE)).toMatchObject({ color: PALETTE.hostile, hatched: true });
    expect(areaStyle("friendly", PALETTE)).toMatchObject({ color: PALETTE.friendly, hatched: false });
    expect(areaStyle("neutral", PALETTE)).toMatchObject({ color: PALETTE.neutral, hatched: false });
    expect(areaStyle("unknown", PALETTE)).toMatchObject({ color: PALETTE.neutral, hatched: false });
  });

  it("比技能预警淡：填充低于预警起始填充，外沿透明度与线宽都低于预警线，斜纹淡于预警斜纹", () => {
    const a = config.groundAreas;
    const t = config.telegraph;
    expect(a.fillAlpha).toBeLessThan(t.fillAlphaStart);
    expect(a.strokeAlpha).toBeLessThan(1);
    expect(a.strokePx).toBeLessThan(t.lineWidthPx);
    expect(a.hatchAlpha).toBeLessThan(t.hatchAlpha);
    expect(areaStyle("hostile", PALETTE)).toMatchObject({ fillAlpha: a.fillAlpha, strokeAlpha: a.strokeAlpha, strokePx: a.strokePx, hatchAlpha: a.hatchAlpha });
  });
});
