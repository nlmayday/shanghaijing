import { afterEach, describe, expect, it } from "vitest";
import { clampCamera, viewTransform, visibleWorldCorners } from "./camera";
import { activeFrame, cameraFrame, setCameraPreset, visibleFrame } from "./camera-frame";
import { screenToWorld } from "./projection";
import config from "./render-config.json";

const BASE_VIEWPORT = cameraFrame("standard");

const MAP = { width: 220, height: 220 };

describe("视口变换", () => {
  // PC 优先：画框是 16:9 的镜头预设（camera-frame.ts），1920×1080 与 1280×720 都正好铺满，只差缩放。
  it("16:9 窗口整体缩放画框，不留边", () => {
    for (const [w, h] of [[1920, 1080], [1280, 720]] as const) {
      const v = viewTransform(w, h);
      expect(v.scale).toBeCloseTo(w / BASE_VIEWPORT.width, 6);
      expect(v.viewW).toBeCloseTo(w, 6);
      expect(v.viewH).toBeCloseTo(h, 6);
      expect(v.offsetX).toBeCloseTo(0, 6);
      expect(v.offsetY).toBeCloseTo(0, 6);
    }
  });

  // 总指挥 2026-12-02（用户试玩意见）：世界画面铺满整个窗口，任何宽高比都不留黑边。以窗口高度为准保持纵向视野，
  // 宽屏横向看得更多（DEC-2026-152 允许 PC 取景放宽）；宽高比上限 21:9，超出部分才裁边。
  it("任何宽高比都铺满窗口，不留黑边", () => {
    for (const [w, h] of [[1920, 1080], [1280, 720], [2560, 1080], [3840, 1080], [1024, 768], [1366, 768]] as const) {
      const v = viewTransform(w, h);
      expect([v.offsetX, v.offsetY, v.viewW, v.viewH], `${w}×${h}`).toEqual([0, 0, w, h]);
    }
  });

  it("21:9 以内按窗口高度缩放：纵向视野不变，宽屏横向看到更多", () => {
    const wide = viewTransform(2400, 1080);
    expect(wide.scale).toBeCloseTo(1080 / BASE_VIEWPORT.height, 6);
    const cam = { x: 100, y: 80 };
    const span = (v: ReturnType<typeof viewTransform>): number => v.viewW / v.scale;
    expect(span(wide)).toBeGreaterThan(span(viewTransform(1920, 1080)));
    expect(1080 / wide.scale).toBeCloseTo(BASE_VIEWPORT.height, 6);
    expect(visibleWorldCorners(cam, wide)).toHaveLength(4);
  });

  it("超过 21:9 时横向只看到 21:9 那么宽，按宽度缩放、上下裁边", () => {
    const v = viewTransform(3840, 1080);
    expect(v.viewW / v.scale).toBeCloseTo((BASE_VIEWPORT.height * 21) / 9, 6);
    expect(v.viewH / v.scale).toBeLessThan(BASE_VIEWPORT.height);
  });

  it("同一宽高比的两种尺寸看到的世界范围（米）相同，只有清晰度不同", () => {
    const cam = { x: 100, y: 80 };
    const a = visibleWorldCorners(cam, viewTransform(1920, 1080));
    const b = visibleWorldCorners(cam, viewTransform(1280, 720));
    a.forEach((p, i) => {
      expect(p.x).toBeCloseTo(b[i]?.x ?? NaN, 6);
      expect(p.y).toBeCloseTo(b[i]?.y ?? NaN, 6);
    });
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

  it("系数 0.6 时看到的范围是默认的 1/0.6 倍，同一宽高比的两种尺寸仍相同", () => {
    const cam = { x: 110, y: 110 };
    const base = span(visibleWorldCorners(cam, viewTransform(1920, 1080)));
    const far = span(visibleWorldCorners(cam, viewTransform(1920, 1080), 0.6));
    expect(far / base).toBeCloseTo(1 / 0.6, 6);
    const pc = visibleWorldCorners(cam, viewTransform(1280, 720), 0.6);
    visibleWorldCorners(cam, viewTransform(1920, 1080), 0.6).forEach((p, i) => {
      expect(p.x).toBeCloseTo(pc[i]?.x ?? NaN, 6);
      expect(p.y).toBeCloseTo(pc[i]?.y ?? NaN, 6);
    });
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
    const before = viewTransform(1920, 1080);
    setCameraPreset("far");
    const after = viewTransform(1920, 1080);
    expect(after.scale).toBeCloseTo(1920 / activeFrame().width, 6);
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
