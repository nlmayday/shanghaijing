// 地图外沿的暗化渐变（w01 2026-12-17）：地图外一圈由透明渐暗到底色，和延伸出去的地表接上，不露黑三角。
import { describe, expect, it } from "vitest";
import { edgeBands } from "./map-edge";

describe("地图外沿暗化带", () => {
  const bands = edgeBands(220, 200, { marginM: 12, steps: 6 });

  it("按步数分圈，每圈宽 marginM ÷ steps，从地图边一圈套一圈往外", () => {
    expect(bands).toHaveLength(6);
    bands.forEach((b, k) => {
      expect(b.inner).toEqual({ x0: -2 * k, y0: -2 * k, x1: 220 + 2 * k, y1: 200 + 2 * k });
      expect(b.outer).toEqual({ x0: -2 * (k + 1), y0: -2 * (k + 1), x1: 220 + 2 * (k + 1), y1: 200 + 2 * (k + 1) });
    });
  });

  it("不透明度由里向外递增，最外一圈完全不透明（与底色接上）", () => {
    for (let k = 1; k < bands.length; k += 1) expect(bands[k]?.alpha ?? 0).toBeGreaterThan(bands[k - 1]?.alpha ?? 1);
    expect(bands[0]?.alpha ?? 0).toBeGreaterThan(0);
    expect(bands[bands.length - 1]?.alpha).toBe(1);
  });

  it("步数或宽度不合法时不画", () => {
    expect(edgeBands(220, 220, { marginM: 0, steps: 6 })).toEqual([]);
    expect(edgeBands(220, 220, { marginM: 12, steps: 0 })).toEqual([]);
  });
});
