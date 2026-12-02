import { afterEach, describe, expect, it } from "vitest";
import { clampCamera, viewTransform, visibleWorldCorners } from "./camera";
import { limitFrame, setCameraPreset, visibleFrame, worldScale } from "./camera-frame";
import { screenToWorld } from "./projection";
import config from "./render-config.json";

const MAP = { width: 220, height: 220 };

describe("视口变换", () => {
  // 固定像素模型（world-projection.md“画面比例基准（mir3 对照）”）：任何窗口都铺满不留边，缩放不随窗口大小变，窗口越大看得越多。
  it("任何宽高比都铺满窗口，不留黑边", () => {
    for (const [w, h] of [[1920, 1080], [1280, 720], [2560, 1080], [3840, 1080], [1024, 768], [1366, 768]] as const) {
      const v = viewTransform(w, h);
      expect([v.offsetX, v.offsetY, v.viewW, v.viewH], `${w}×${h}`).toEqual([0, 0, w, h]);
    }
  });

  it("缩放就是固定像素缩放（camera-frame.ts 的 worldScale）", () => {
    for (const [w, h] of [[1920, 1080], [1280, 720], [2560, 1440]] as const) expect(viewTransform(w, h).scale).toBeCloseTo(worldScale(w, h), 9);
  });

  it("窗口越大看得越多：1920×1080 比 1280×720 看到的世界范围大", () => {
    const cam = { x: 100, y: 80 };
    const span = (c: { x: number; y: number }[]): number => Math.hypot((c[0]?.x ?? 0) - (c[2]?.x ?? 0), (c[0]?.y ?? 0) - (c[2]?.y ?? 0));
    const big = span(visibleWorldCorners(cam, viewTransform(1920, 1080)));
    const small = span(visibleWorldCorners(cam, viewTransform(1280, 720)));
    expect(big / small).toBeCloseTo(1.5, 6);
  });

  it("超宽屏也不放大：缩放固定，21:9 上限改由上限框与遮罩体现（camera-frame.ts 的 limitBoxPx）", () => {
    expect(viewTransform(1680, 540).scale).toBeCloseTo(viewTransform(1280, 720).scale, 9);
  });
});

describe("镜头", () => {
  it("跟随角色", () => {
    expect(clampCamera(MAP, { x: 110, y: 100 })).toEqual({ x: 110, y: 100 });
  });

  it("在地图边界处被夹住，看到的四个角都在地图内", () => {
    for (const target of [
      { x: 0, y: 0 },
      { x: 220, y: 220 },
      { x: 0, y: 220 },
      { x: 220, y: 0 },
      { x: 3, y: 150 },
    ]) {
      const cam = clampCamera(MAP, target, 1, visibleFrame(844, 390));
      for (const c of visibleWorldCorners(cam, viewTransform(844, 390))) {
        expect(c.x).toBeGreaterThanOrEqual(-1e-9);
        expect(c.y).toBeGreaterThanOrEqual(-1e-9);
        expect(c.x).toBeLessThanOrEqual(220 + 1e-9);
        expect(c.y).toBeLessThanOrEqual(220 + 1e-9);
      }
    }
  });

  it("夹住时贴着边，不多退", () => {
    const cam = clampCamera(MAP, { x: 0, y: 110 }, 1, visibleFrame(844, 390));
    const corners = visibleWorldCorners(cam, viewTransform(844, 390));
    expect(Math.min(...corners.map((c) => c.x))).toBeCloseTo(0, 6);
  });

  it("大屏按上限框夹边（不按整个窗口）：角色在地图边上时仍在上限框里，框外是遮罩", () => {
    const frame = limitFrame(2560, 1440);
    expect(frame.width).toBeCloseTo(visibleFrame(1920, 1080).width, 6);
    const cam = clampCamera(MAP, { x: 2, y: 110 }, 1, frame);
    const looser = clampCamera(MAP, { x: 2, y: 110 }, 1, visibleFrame(2560, 1440));
    expect(Math.abs(cam.x - 2)).toBeLessThan(Math.abs(looser.x - 2));
  });

  it("地图比视野还小时居中", () => {
    expect(clampCamera({ width: 20, height: 20 }, { x: 0, y: 19 })).toEqual({ x: 10, y: 10 });
  });

  it("屏幕中心对应镜头位置", () => {
    const v = viewTransform(1280, 720);
    const cam = { x: 50, y: 60 };
    const corners = visibleWorldCorners(cam, v);
    const cx = corners.reduce((s, c) => s + c.x, 0) / 4;
    const cy = corners.reduce((s, c) => s + c.y, 0) / 4;
    expect(cx).toBeCloseTo(50, 6);
    expect(cy).toBeCloseTo(60, 6);
    expect(screenToWorld(0, 0, 0)).toEqual({ x: 0, y: 0 });
  });
});

describe("场景镜头系数", () => {
  const span = (corners: { x: number; y: number }[]) => Math.hypot((corners[0]?.x ?? 0) - (corners[2]?.x ?? 0), (corners[0]?.y ?? 0) - (corners[2]?.y ?? 0));

  it("系数 0.6 时看到的范围是默认的 1/0.6 倍", () => {
    const cam = { x: 110, y: 110 };
    for (const [w, h] of [[1920, 1080], [1280, 720]] as const) {
      const base = span(visibleWorldCorners(cam, viewTransform(w, h)));
      const far = span(visibleWorldCorners(cam, viewTransform(w, h), 0.6));
      expect(far / base).toBeCloseTo(1 / 0.6, 6);
    }
  });

  it("拉远后镜头仍夹在地图内", () => {
    const cam = clampCamera(MAP, { x: 0, y: 0 }, 0.6, visibleFrame(844, 390));
    for (const c of visibleWorldCorners(cam, viewTransform(844, 390), 0.6)) {
      expect(c.x).toBeGreaterThanOrEqual(-1e-9);
      expect(c.y).toBeGreaterThanOrEqual(-1e-9);
    }
  });
});

// P2-C11 世界接线：换镜头档位后，视口缩放与镜头夹边都按新画框算（运行中生效）。
describe("换镜头档位", () => {
  afterEach(() => setCameraPreset(config.cameraPreset));

  it("远档画框更大：同一窗口缩放更小，看到的世界范围更大", () => {
    const before = viewTransform(1280, 720);
    setCameraPreset("far");
    const after = viewTransform(1280, 720);
    expect(after.scale).toBeCloseTo(worldScale(1280, 720, "far"), 6);
    expect(after.scale).toBeLessThan(before.scale);
    const cam = { x: 110, y: 110 };
    const span = (v: typeof before): number => {
      const c = visibleWorldCorners(cam, v);
      return Math.abs((c[1]?.x ?? 0) - (c[3]?.x ?? 0));
    };
    expect(span(after)).toBeGreaterThan(span(before));
  });

  it("镜头夹边按当前画框：远档在地图边上夹得更靠里", () => {
    const near = clampCamera(MAP, { x: 0, y: 110 });
    setCameraPreset("far");
    const far = clampCamera(MAP, { x: 0, y: 110 });
    expect(far.x).toBeGreaterThan(near.x);
  });
});
