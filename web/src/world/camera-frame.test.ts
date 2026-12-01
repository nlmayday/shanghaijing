import { describe, expect, it } from "vitest";
import { CAMERA_PRESETS, cameraFrame, pickPreset } from "./camera-frame";
import config from "./render-config.json";

// PC 镜头（2026-12-01 用户决定 PC 优先）：世界画面是固定的 16:9 逻辑画框，横向看到的米数由预设决定；
// 窗口只整体缩放这个画框，不多显示世界（world-projection.md §2）。投影常量 30/15/36.75 不变。
const ACROSS_PX_PER_M = config.tileHalfWidthPx * Math.SQRT2;

describe("镜头画框", () => {
  it("默认档（2026-12-01 用户定）横向约 25 米", () => {
    expect(config.cameraPreset).toBe("standard");
    expect(cameraFrame("standard").width / ACROSS_PX_PER_M).toBeCloseTo(25, 6);
  });

  it("比选用的三档预设：横向约 24、30、36 米", () => {
    expect(Object.keys(CAMERA_PRESETS)).toEqual(["standard", "near", "mid", "far"]);
    expect(cameraFrame("near").width / ACROSS_PX_PER_M).toBeCloseTo(24, 6);
    expect(cameraFrame("mid").width / ACROSS_PX_PER_M).toBeCloseTo(30, 6);
    expect(cameraFrame("far").width / ACROSS_PX_PER_M).toBeCloseTo(36, 6);
  });

  it("画框是 16:9，1920×1080 下正好铺满不留边", () => {
    for (const p of ["standard", "near", "mid", "far"] as const) {
      const f = cameraFrame(p);
      expect(f.width / f.height).toBeCloseTo(16 / 9, 6);
    }
  });

  it("默认档取渲染配置；开发构建可用 ?cam= 覆盖，写错或正式构建时用默认", () => {
    expect(pickPreset("", true)).toBe(config.cameraPreset);
    expect(pickPreset("#/world?cam=far", true)).toBe("far");
    expect(pickPreset("#/world?units=3&cam=near", true)).toBe("near");
    expect(pickPreset("#/world?cam=zzz", true)).toBe(config.cameraPreset);
    expect(pickPreset("#/world?cam=far", false)).toBe(config.cameraPreset);
  });
});
