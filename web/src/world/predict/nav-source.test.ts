import { describe, expect, it } from "vitest";
import { buildNavGrid } from "../movement/navgrid";
import { parseBakedMap } from "./bake-map";
import { verifyPath, whiteboxFromBake } from "./nav-source";
import { readSampleJson } from "./testing";

const map = parseBakedMap(readSampleJson("expected.bake.json"));
const start = { xMm: 4000, yMm: 7000 };

describe("烘焙产物作寻路数据源", () => {
  const nav = buildNavGrid(whiteboxFromBake(map, start), 0.5);

  it("寻路绕开墙，路径经整数边表复核通过", () => {
    const path = nav.findPath({ x: 4, y: 7 }, { x: 16, y: 7 });
    expect(path).not.toBeNull();
    const wp = (path ?? []).map((p) => ({ xMm: Math.round(p.x * 1000), yMm: Math.round(p.y * 1000) }));
    expect(wp.length).toBeGreaterThan(1);
    expect(verifyPath(map, start, wp)).toBe(true);
  });

  it("直穿墙的路径复核不通过", () => {
    expect(verifyPath(map, start, [{ xMm: 16000, yMm: 7000 }])).toBe(false);
  });

  it("墙内不可走", () => {
    expect(nav.walkable(10, 7)).toBe(false);
    expect(nav.walkable(4, 7)).toBe(true);
  });
});
