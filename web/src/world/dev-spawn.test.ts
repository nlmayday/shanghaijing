import { describe, expect, it } from "vitest";
import { withDevSpawn } from "./dev-spawn";
import { parseBakedMap } from "./predict/bake-map";
import { readSampleJson } from "./predict/testing";

const bake = { ...parseBakedMap(readSampleJson("expected.bake.json")), widthMm: 256000, heightMm: 256000 };

describe("开发预览：?spawn=x,y 把出生点挪到指定位置（米）", () => {
  it("给了合法坐标，第一个出生点换成它（不改原对象）", () => {
    const moved = withDevSpawn(bake, "#/world?units=0&spawn=184,150");
    expect(moved.spawnPoints[0]).toMatchObject({ xMm: 184000, yMm: 150000 });
    expect(moved.spawnPoints.length).toBe(Math.max(1, bake.spawnPoints.length));
    expect(moved).not.toBe(bake);
  });

  it("没给、格式不对或超出地图：原样返回", () => {
    expect(withDevSpawn(bake, "#/world")).toBe(bake);
    expect(withDevSpawn(bake, "#/world?spawn=abc")).toBe(bake);
    expect(withDevSpawn(bake, "#/world?spawn=1")).toBe(bake);
    expect(withDevSpawn(bake, `#/world?spawn=${bake.widthMm / 1000 + 5},1`)).toBe(bake);
  });
});
