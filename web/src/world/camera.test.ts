import { describe, expect, it } from "vitest";
import { clampCamera, viewTransform, visibleWorldCorners } from "./camera";
import { screenToWorld } from "./projection";

const MAP = { width: 220, height: 220 };

describe("视口变换", () => {
  it("844×390 是基准：不缩放、没有留边", () => {
    expect(viewTransform(844, 390)).toEqual({ scale: 1, viewW: 844, viewH: 390, offsetX: 0, offsetY: 0 });
  });

  it("1280×720 整体放大，多出来的部分留边，不多显示世界", () => {
    const v = viewTransform(1280, 720);
    expect(v.scale).toBeCloseTo(1280 / 844, 6);
    expect(v.viewW).toBe(1280);
    expect(v.viewH).toBeCloseTo(390 * (1280 / 844), 6);
    expect(v.offsetY).toBeGreaterThan(0);
  });

  it("两种视口看到的世界范围（米）相同，只有清晰度不同", () => {
    const cam = { x: 100, y: 80 };
    const a = visibleWorldCorners(cam, viewTransform(844, 390));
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
      const cam = clampCamera(MAP, target);
      for (const c of visibleWorldCorners(cam, viewTransform(844, 390))) {
        expect(c.x).toBeGreaterThanOrEqual(-1e-9);
        expect(c.y).toBeGreaterThanOrEqual(-1e-9);
        expect(c.x).toBeLessThanOrEqual(220 + 1e-9);
        expect(c.y).toBeLessThanOrEqual(220 + 1e-9);
      }
    }
  });

  it("夹住时贴着边，不多退", () => {
    const cam = clampCamera(MAP, { x: 0, y: 110 });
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
