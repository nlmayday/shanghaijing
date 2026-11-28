import { describe, expect, it } from "vitest";
import whitebox from "./data/whitebox-qh.json";
import { parseWhiteboxMap } from "./map";
import { buildNavGrid } from "./movement/navgrid";
import { scatterUnits } from "./population";

const map = parseWhiteboxMap(whitebox);
const nav = buildNavGrid(map, 1);

describe("原型里的静止单位", () => {
  it("同一种子同样的结果；数量按要求", () => {
    const a = scatterUnits(map, nav, 200, 7);
    expect(a).toHaveLength(200);
    expect(scatterUnits(map, nav, 200, 7)).toEqual(a);
  });

  it("都落在可走的位置，ID 唯一", () => {
    const units = scatterUnits(map, nav, 300, 1);
    expect(units.every((u) => nav.walkable(u.x, u.y))).toBe(true);
    expect(new Set(units.map((u) => u.id)).size).toBe(300);
  });

  it("前几个单位放在出生点附近，打开页面就能看到", () => {
    const [first] = scatterUnits(map, nav, 10, 1);
    expect(Math.hypot((first?.x ?? 0) - map.spawn.x, (first?.y ?? 0) - map.spawn.y)).toBeLessThan(15);
  });
});
