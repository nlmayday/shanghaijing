import { describe, expect, it } from "vitest";
import { buildNavGrid } from "../movement/navgrid";
import { parseBakedMap } from "./bake-map";
import { sitesOf, verifyPath, whiteboxFromBake } from "./nav-source";
import type { BakedMarker } from "./bake-types";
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

// P2-C14：青丘外围补上精英点、妖王场地、区域出口的表现——烘焙标记里启用的 ELITE、BOSS_ARENA、GATE 画成地面圈（米），其余标记不画。
describe("地点圈（精英点、妖王场地、区域出口）", () => {
  const marker = (id: string, type: string, enabled = true, radiusMm = 8000): BakedMarker => ({ id, type, xMm: 10000, yMm: 20000, radiusMm, enabled, artId: null });
  it("启用的精英点、妖王场地、区域出口各成一个圈；停用的、其他类型、没有半径的不画", () => {
    const sites = sitesOf([marker("el", "ELITE"), marker("el2", "ELITE", false), marker("boss", "BOSS_ARENA", true, 14000), marker("gate", "GATE", true, 5000), marker("lm", "LANDMARK"), marker("ex", "EXTRACTION"), marker("zero", "GATE", true, 0)]);
    expect(sites).toEqual([
      { id: "el", kind: "elite", x: 10, y: 20, r: 8 },
      { id: "boss", kind: "boss", x: 10, y: 20, r: 14 },
      { id: "gate", kind: "portal", x: 10, y: 20, r: 5 },
    ]);
  });
  it("白盒地图带上地点圈", () => {
    expect(whiteboxFromBake({ ...map, markers: [marker("boss", "BOSS_ARENA")] }, start).sites).toHaveLength(1);
  });
});
