// P2-C15：毒域、火域、治疗区域用不同的边缘形状，不只靠颜色（键名经后端登记，DEC-153）。
import { describe, expect, it } from "vitest";
import { edgeStrokes, zoneEdgeOf } from "./telegraph-edge";
import config from "./telegraph-edge-config.json";

const SQUARE = [
  { sx: 0, sy: 0 },
  { sx: 100, sy: 0 },
  { sx: 100, sy: 100 },
  { sx: 0, sy: 100 },
];

describe("zoneEdgeOf", () => {
  it("三个区域键各有边缘，其余（含空、形状键）是实线", () => {
    expect(zoneEdgeOf("fx_telegraph_zone_poison")).toBe("poison");
    expect(zoneEdgeOf("fx_telegraph_zone_fire")).toBe("fire");
    expect(zoneEdgeOf("fx_telegraph_zone_heal")).toBe("heal");
    expect(zoneEdgeOf("fx_telegraph_circle")).toBe("solid");
    expect(zoneEdgeOf("")).toBe("solid");
  });
});

describe("edgeStrokes", () => {
  it("实线：原样一条闭合折线", () => {
    expect(edgeStrokes(SQUARE, "solid")).toEqual({ paths: [{ points: SQUARE, closed: true }], dots: [] });
  });

  it("毒：断开的波浪虚线，多段、每段偏离原边不超过波幅", () => {
    const { paths, dots } = edgeStrokes(SQUARE, "poison");
    expect(paths.length).toBeGreaterThan(4);
    expect(dots).toEqual([]);
    for (const p of paths) {
      expect(p.closed).toBe(false);
      for (const q of p.points) {
        const off = Math.min(Math.abs(q.sx), Math.abs(q.sx - 100), Math.abs(q.sy), Math.abs(q.sy - 100));
        expect(off).toBeLessThanOrEqual(config.waveAmplitudePx + 1e-6);
      }
    }
  });

  it("火：一条闭合锯齿，齿尖向外，点比原形多", () => {
    const { paths } = edgeStrokes(SQUARE, "fire");
    expect(paths).toHaveLength(1);
    expect(paths[0]!.closed).toBe(true);
    expect(paths[0]!.points.length).toBeGreaterThan(SQUARE.length * 3);
    const outside = paths[0]!.points.filter((q) => q.sx < -0.5 || q.sx > 100.5 || q.sy < -0.5 || q.sy > 100.5);
    expect(outside.length).toBeGreaterThan(0);
  });

  it("治疗：点线（只有圆点，没有折线），间距按配置", () => {
    const { paths, dots } = edgeStrokes(SQUARE, "heal");
    expect(paths).toEqual([]);
    expect(dots.length).toBe(Math.floor(400 / config.dotSpacingPx));
  });
});
