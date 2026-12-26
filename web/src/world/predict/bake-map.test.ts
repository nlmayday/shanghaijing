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

  it("读出地点标记（类型、位置、半径、是否启用）与复活点（名称文案键可选）；没有这两项时为空（P2-C10 区域地图）", () => {
    expect(map.markers).toEqual([
      { id: "extract_n", type: "EXTRACTION", xMm: 10000, yMm: 18000, radiusMm: 1500, enabled: true, artId: null },
      { id: "elite_e", type: "ELITE", xMm: 17000, yMm: 18000, radiusMm: 1500, enabled: false, artId: null },
    ]);
    expect(map.respawnPoints).toEqual([{ id: "respawn_camp", xMm: 4000, yMm: 2000, nameKey: null }]);
    const raw = readSampleJson("expected.bake.json") as Record<string, unknown>;
    const named = parseBakedMap({ ...raw, respawn_points: [{ id: "r", x_mm: 1, y_mm: 2, name_key: "loc.x" }] });
    expect(named.respawnPoints).toEqual([{ id: "r", xMm: 1, yMm: 2, nameKey: "loc.x" }]);
    const bare = Object.fromEntries(Object.entries(raw).filter(([k]) => k !== "markers" && k !== "respawn_points"));
    const empty = parseBakedMap(bare);
    expect(empty.markers).toEqual([]);
    expect(empty.respawnPoints).toEqual([]);
  });

  // 地标的美术 ID 随烘焙标记下发（后端 f71bdb1a）：键 art_id，没有美术的标记不输出这个键。
  it("标记的 art_id 读成 artId；没有这个键为 null", () => {
    const raw = readSampleJson("expected.bake.json") as Record<string, unknown>;
    const m = parseBakedMap({ ...raw, markers: [{ id: "lm", marker_type: "LANDMARK", x_mm: 1, y_mm: 2, enabled: true, art_id: "ENV_X_LANDMARK_V001" }, { id: "lm2", marker_type: "LANDMARK", x_mm: 3, y_mm: 4 }] });
    expect(m.markers.map((x) => x.artId)).toEqual(["ENV_X_LANDMARK_V001", null]);
  });

  // 摆件（后端 b6a77ec8，data/maps/README.md §2.6）：顶层可选 props，已展开，每件一条；mirror 为水平镜像。
  it("顶层 props 读成 props（毫米、镜像）；没有这个键为空；mirror 不是布尔值抛错", () => {
    const raw = readSampleJson("expected.bake.json") as Record<string, unknown>;
    const props = [
      { id: "qh_fence_nw#1", art_id: "ENV_W01CAMP_FENCESTRAIGHT_LANDMARK_V001", x_mm: 10000, y_mm: 46000, mirror: true },
      { id: "qh_tent", art_id: "ENV_W01CAMP_TENT_LANDMARK_V001", x_mm: 1, y_mm: 2 },
    ];
    expect(parseBakedMap({ ...raw, props }).props).toEqual([
      { id: "qh_fence_nw#1", artId: "ENV_W01CAMP_FENCESTRAIGHT_LANDMARK_V001", xMm: 10000, yMm: 46000, mirror: true },
      { id: "qh_tent", artId: "ENV_W01CAMP_TENT_LANDMARK_V001", xMm: 1, yMm: 2, mirror: false },
    ]);
    expect(parseBakedMap(raw).props).toEqual([]);
    expect(() => parseBakedMap({ ...raw, props: [{ ...props[0], mirror: "yes" }] })).toThrow(/props\[0\]\.mirror/u);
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

describe("地表材质层 ground（P1-C20）", () => {
  const sample = readSampleJson("expected.bake.json") as Record<string, unknown>;
  const withGround = (ground: unknown): unknown => ({ ...sample, ground });

  it("没有 ground 键：默认草地，没有区域与路线", () => {
    const { ground, ...rest } = sample;
    void ground;
    expect(parseBakedMap(rest).ground).toEqual({ defaultMaterial: "grass", areas: [], paths: [] });
  });

  it("读出默认材质、多边形区域与带宽路线（整数毫米，原样顺序）", () => {
    const g = parseBakedMap(
      withGround({
        default: "grass",
        areas: [{ material: "stone", polygon_mm: [[0, 0], [1000, 0], [1000, 1000]] }],
        paths: [{ material: "dirt", points_mm: [[0, 0], [5000, 0], [5000, 5000]], width_mm: 3000 }],
      }),
    ).ground;
    expect(g.defaultMaterial).toBe("grass");
    expect(g.areas).toEqual([{ material: "stone", pointsMm: [[0, 0], [1000, 0], [1000, 1000]] }]);
    expect(g.paths).toEqual([{ material: "dirt", pointsMm: [[0, 0], [5000, 0], [5000, 5000]], widthMm: 3000 }]);
  });

  it("格式不对时报错：多边形少于 3 点、路线少于 2 点、带宽不为正", () => {
    expect(() => parseBakedMap(withGround({ default: "grass", areas: [{ material: "stone", polygon_mm: [[0, 0], [1, 1]] }] }))).toThrow();
    expect(() => parseBakedMap(withGround({ default: "grass", paths: [{ material: "dirt", points_mm: [[0, 0]], width_mm: 10 }] }))).toThrow();
    expect(() => parseBakedMap(withGround({ default: "grass", paths: [{ material: "dirt", points_mm: [[0, 0], [1, 1]], width_mm: 0 }] }))).toThrow();
  });
});
