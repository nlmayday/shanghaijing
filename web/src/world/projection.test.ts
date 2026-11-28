import { describe, expect, it } from "vitest";
import { screenToWorld, worldToScreen, worldCircleRadiiPx } from "./projection";

// docs/architecture/world-projection.md §2：屏幕x=(x−y)×24，屏幕y=−(x+y)×12−z×29.4
describe("世界米坐标与屏幕像素", () => {
  it("合同里的样例", () => {
    expect(worldToScreen({ x: 1, y: 0, z: 0 })).toEqual({ sx: 24, sy: -12 });
    expect(worldToScreen({ x: 0, y: 1, z: 0 })).toEqual({ sx: -24, sy: -12 });
    expect(worldToScreen({ x: 0, y: 0, z: 1 })).toEqual({ sx: 0, sy: -29.4 });
    // 东北在屏幕正上方
    const ne = worldToScreen({ x: 1, y: 1, z: 0 });
    expect(ne.sx).toBe(0);
    expect(ne.sy).toBeLessThan(0);
  });

  it("一米见方的地面是 48×24 的菱形", () => {
    const pts = [
      worldToScreen({ x: 0, y: 0, z: 0 }),
      worldToScreen({ x: 1, y: 0, z: 0 }),
      worldToScreen({ x: 1, y: 1, z: 0 }),
      worldToScreen({ x: 0, y: 1, z: 0 }),
    ];
    const xs = pts.map((p) => p.sx);
    const ys = pts.map((p) => p.sy);
    expect(Math.max(...xs) - Math.min(...xs)).toBe(48);
    expect(Math.max(...ys) - Math.min(...ys)).toBe(24);
  });

  it("半径 6 米的圈约 407×204 像素", () => {
    const { rx, ry } = worldCircleRadiiPx(6);
    expect(Math.round(rx * 2)).toBe(407);
    expect(Math.round(ry * 2)).toBe(204);
  });

  it("往返误差小于半个像素（地面与高处，抽样整张地图）", () => {
    let worst = 0;
    for (let i = 0; i < 2000; i += 1) {
      const p = { x: (i * 37.13) % 220, y: (i * 91.7) % 220, z: (i % 7) * 0.5 };
      const s = worldToScreen(p);
      const back = screenToWorld(s.sx, s.sy, p.z);
      const again = worldToScreen({ ...back, z: p.z });
      worst = Math.max(worst, Math.hypot(again.sx - s.sx, again.sy - s.sy));
      expect(Math.abs(back.x - p.x)).toBeLessThan(1e-9);
      expect(Math.abs(back.y - p.y)).toBeLessThan(1e-9);
    }
    expect(worst).toBeLessThan(0.5);
  });
});
