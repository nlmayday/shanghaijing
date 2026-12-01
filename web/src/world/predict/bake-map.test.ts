import { describe, expect, it } from "vitest";
import { isSegmentBlocked, isStandable, parseBakedMap } from "./bake-map";
import { readSampleJson } from "./testing";

interface ProbeFile {
  readonly points: readonly { blocker_id: string; x_mm: number; y_mm: number; standable: boolean }[];
  readonly segments: readonly { name: string; a_mm: [number, number]; b_mm: [number, number]; blocked: boolean }[];
}

const map = parseBakedMap(readSampleJson("expected.bake.json"));
const probes = readSampleJson("expected.probes.json") as ProbeFile;

describe("烘焙产物读取", () => {
  it("读出尺寸、网格与阻挡边表", () => {
    expect(map.mapId).toBe("test_s05_square");
    expect(map.widthMm).toBe(20000);
    expect(map.cols).toBe(40);
    expect(map.walkable).toHaveLength(40);
    expect(map.blockers.map((b) => b.id)).toEqual(["blk_wall", "blk_rock"]);
  });

  it("刷怪圆的 dev_only（开发练功点）读成 devOnly；没写为 false", () => {
    expect(map.spawnCircles.length).toBeGreaterThan(0);
    expect(map.spawnCircles.every((c) => !c.devOnly)).toBe(true);
    const raw = readSampleJson("expected.bake.json") as { spawn_circles: Record<string, unknown>[] };
    const dev = parseBakedMap({ ...raw, spawn_circles: raw.spawn_circles.map((c) => ({ ...c, dev_only: true })) });
    expect(dev.spawnCircles.every((c) => c.devOnly)).toBe(true);
  });

  it("缺字段或类型不对时抛错并带上字段名", () => {
    expect(() => parseBakedMap(null)).toThrow(/bake/);
    expect(() => parseBakedMap({ bake_format: 1 })).toThrow(/size_mm missing/);
  });
});

describe("与服务端同一条判定（0.25 米探针）", () => {
  it("每个探针点的可站立结果与期望文件一致", () => {
    expect(probes.points.length).toBeGreaterThan(100);
    const wrong = probes.points.filter((p) => isStandable(map, p.x_mm, p.y_mm) !== p.standable);
    expect(wrong).toEqual([]);
  });

  it("每条探针线段的被挡结果与期望文件一致", () => {
    expect(probes.segments.length).toBe(7);
    for (const s of probes.segments) {
      expect([s.name, isSegmentBlocked(map, s.a_mm[0], s.a_mm[1], s.b_mm[0], s.b_mm[1])]).toEqual([s.name, s.blocked]);
    }
  });

  it("边上与地图外沿的点", () => {
    expect(isStandable(map, 8000, 7000)).toBe(false); // 在边上
    expect(isStandable(map, 7999, 7000)).toBe(true);
    expect(isStandable(map, 10000, 7000)).toBe(false); // 在墙内
    expect(isStandable(map, 0, 0)).toBe(true);
    expect(isStandable(map, -1, 5)).toBe(false);
    expect(isStandable(map, 20001, 5)).toBe(false);
  });
});
