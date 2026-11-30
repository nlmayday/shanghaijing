import { describe, expect, it } from "vitest";
import { parseBakedMap } from "./bake-map";
import { simplifyPath } from "./path-simplify";
import { readSampleJson } from "./testing";

const base = parseBakedMap(readSampleJson("expected.bake.json"));
const open = { ...base, blockers: [] };
const p = (xMm: number, yMm: number) => ({ xMm, yMm });
const EPS = 10;

describe("点地路径简化", () => {
  it("去掉同一直线上的中间点", () => {
    const out = simplifyPath(open, p(1000, 7000), [p(2000, 7000), p(3000, 7000), p(4000, 7000)], EPS);
    expect(out).toEqual([p(4000, 7000)]);
  });

  it("没有遮挡时把折线拉直成一段", () => {
    const out = simplifyPath(open, p(1000, 7000), [p(2000, 7500), p(3000, 7000), p(4000, 8000)], EPS);
    expect(out).toEqual([p(4000, 8000)]);
  });

  it("有阻挡时保留拐点，终点不变", () => {
    const wall = {
      id: "w",
      minX: 2400,
      maxX: 2600,
      minY: 6000,
      maxY: 7200,
      edges: [
        [2400, 6000, 2600, 6000],
        [2600, 6000, 2600, 7200],
        [2600, 7200, 2400, 7200],
        [2400, 7200, 2400, 6000],
      ],
    };
    const map = { ...open, blockers: [wall] } as unknown as typeof open;
    const out = simplifyPath(map, p(1000, 6600), [p(2000, 7400), p(3000, 7400), p(4000, 6600)], EPS);
    expect(out.length).toBeGreaterThan(1);
    expect(out[out.length - 1]).toEqual(p(4000, 6600));
  });

  it("折返的绕路被拉直，终点不变", () => {
    const out = simplifyPath(open, p(1000, 7000), [p(3000, 7000), p(2000, 7000)], EPS);
    expect(out).toEqual([p(2000, 7000)]);
  });

  it("空路径返回空", () => {
    expect(simplifyPath(open, p(1000, 7000), [], EPS)).toEqual([]);
  });
});
