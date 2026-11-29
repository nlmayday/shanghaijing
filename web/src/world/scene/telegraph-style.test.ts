import { describe, expect, it } from "vitest";
import config from "../render-config.json";
import { fpsBand, telegraphStyle } from "./telegraph-style";

describe("预警画法", () => {
  it("低画质档下预警仍然显示：有填充、有描边，敌方仍有斜纹", () => {
    for (const progress of [0, 0.5, 1]) {
      const s = telegraphStyle("low", true, progress);
      expect(s.visible).toBe(true);
      expect(s.fillAlpha).toBeGreaterThan(0);
      expect(s.lineWidthPx).toBeGreaterThan(0);
      expect(s.hatch).toBe(true);
    }
  });

  it("高画质：填充随前摇进度由起点升到峰值", () => {
    expect(telegraphStyle("high", false, 0).fillAlpha).toBeCloseTo(config.telegraph.fillAlphaStart, 9);
    expect(telegraphStyle("high", false, 1).fillAlpha).toBeCloseTo(config.telegraph.fillAlphaPeak, 9);
    expect(telegraphStyle("high", false, 0.5).fillAlpha).toBeGreaterThan(config.telegraph.fillAlphaStart);
  });

  it("自己的预警不叠斜纹；进度越界按边界处理", () => {
    expect(telegraphStyle("high", false, 0.3).hatch).toBe(false);
    expect(telegraphStyle("high", true, 0.3).hatch).toBe(true);
    expect(telegraphStyle("high", false, 9).fillAlpha).toBeCloseTo(config.telegraph.fillAlphaPeak, 9);
    expect(telegraphStyle("high", false, -1).fillAlpha).toBeCloseTo(config.telegraph.fillAlphaStart, 9);
  });

  it("帧率分档取渲染配置的阈值", () => {
    expect(fpsBand(config.telegraph.fpsBandHigh)).toBe("high");
    expect(fpsBand(config.telegraph.fpsBandMid)).toBe("mid");
    expect(fpsBand(config.telegraph.fpsBandMid - 1)).toBe("low");
  });
});
