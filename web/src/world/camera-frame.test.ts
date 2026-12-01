import { afterEach, describe, expect, it, vi } from "vitest";
import { activeFrame, activePreset, CAMERA_PRESETS, cameraFrame, pickPreset, setCameraPreset, subscribeFrame } from "./camera-frame";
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

// P2-C11 世界接线：设置里的“镜头远近”运行中换档，不用重进游戏。
describe("运行中换档", () => {
  afterEach(() => setCameraPreset(config.cameraPreset as keyof typeof CAMERA_PRESETS));

  it("换档后当前画框就是该档的画框", () => {
    setCameraPreset("far");
    expect(activePreset()).toBe("far");
    expect(activeFrame()).toEqual(cameraFrame("far"));
    setCameraPreset("near");
    expect(activeFrame().width).toBeCloseTo(cameraFrame("near").width, 6);
  });

  it("不认识的档位不改画框", () => {
    setCameraPreset("mid");
    setCameraPreset("zzz");
    expect(activePreset()).toBe("mid");
  });

  it("换档通知订阅者；同一档重复设置不通知；退订后不再通知", () => {
    const listener = vi.fn();
    const off = subscribeFrame(listener);
    setCameraPreset("far");
    setCameraPreset("far");
    expect(listener).toHaveBeenCalledTimes(1);
    off();
    setCameraPreset("mid");
    expect(listener).toHaveBeenCalledTimes(1);
  });
});
