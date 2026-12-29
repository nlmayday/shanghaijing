import { describe, expect, it } from "vitest";
import { parseBakedMap } from "../../../world/predict/bake-map";
import { readSampleJson } from "../../../world/predict/testing";
import type { MapViewState } from "../../../state/world/map-view";
import { pointLabel, shownRegions } from "./map-model";
import { EntityKind } from "../../../gen/shj/v1/common_types_pb";
import { minimapMarksFromView, regionMapFromView, regionPointsFromView, seenWaystonesOf, worldMapFromView, type SeenWaystone } from "./server-map-view";
import { SHAPE } from "./test-helpers";

// P2-C10 接 S07h（后端 2026-12-27；总指挥裁定 2026-12-27）：地图窗口与小地图按服务端地图视图画。
// 只画营地、已激活界碑、出口、复活点、任务目标；视野里看得见但没激活的界碑另标“未激活”。
// 风险、关闭、容量视图里没有：不显示、不放占位。界碑不是传送入口（ISS-281），世界地图不出现传送按钮。
const raw = readSampleJson("expected.bake.json") as Record<string, unknown>;
const bake = parseBakedMap({
  ...raw,
  respawn_points: [
    { id: "respawn_camp", x_mm: 4000, y_mm: 2000, name_key: "loc.world.respawn.camp" },
    { id: "respawn_far", x_mm: 15000, y_mm: 15000 },
  ],
});

const VIEW: MapViewState = {
  mapId: "w02",
  regions: [
    { regionId: "qingqiu", discovered: true, nameKey: "loc.world.region.qingqiu", mapIds: ["w01"], campLandmarkIds: [] },
    { regionId: "heishui", discovered: true, nameKey: "loc.world.region.heishui", mapIds: ["w02"], campLandmarkIds: ["lm_bs_waystone"] },
    { regionId: "chiyan", discovered: false, nameKey: "", mapIds: [], campLandmarkIds: [] },
  ],
  sites: [
    { kind: "camp", siteId: "lm_bs_waystone", xMm: 3500, yMm: 3500, destMapId: "" },
    { kind: "respawn", siteId: "respawn_camp", xMm: 4000, yMm: 2000, destMapId: "" },
    { kind: "waystone", siteId: "lm_bs_waystone", xMm: 110_000, yMm: 188_000, destMapId: "" },
    { kind: "exit", siteId: "gate_bs_city", xMm: 98_000, yMm: 204_000, destMapId: "town01" },
    { kind: "respawn", siteId: "respawn_far", xMm: 15_000, yMm: 15_000, destMapId: "" },
    { kind: "respawn", siteId: "respawn_nameless", xMm: 1000, yMm: 1000, destMapId: "" },
  ],
  waystones: [{ landmarkId: "lm_bs_waystone", nameKey: "loc.world.landmark.bs_waystone", mapId: "w02", regionId: "heishui", position: { xMm: 110_000, yMm: 188_000 } }],
  questMarks: [
    { questId: "mq201", objectiveId: "o1", mapId: "w02", xMm: 50_000, yMm: 60_000, submit: false },
    { questId: "mq201", objectiveId: "", mapId: "w02", xMm: 100_000, yMm: 190_000, submit: true },
    { questId: "mq105", objectiveId: "o2", mapId: "w01", xMm: 1000, yMm: 1000, submit: false },
  ],
};

const INACTIVE: readonly SeenWaystone[] = [{ landmarkId: "lm_cy_waystone", nameKey: "loc.world.landmark.cy_waystone", xMm: 27_000, yMm: 196_000, active: false }];

describe("服务端地图视图 → 区域地点", () => {
  const points = regionPointsFromView(VIEW, bake, []);

  // 实机 2026-12-27：营地的 site_id 是界碑 ID（maps.yaml camp_point_id），名字要按所在安全区里带名字的复活点取（泽畔寨）。
  it("地点换成米；营地名取所在安全区里带名字的复活点，复活点名按烘焙数据里同 ID 的复活点取，没有用通用文案", () => {
    expect(points.filter((p) => p.kind === "camp" || p.kind === "respawn").map((p) => [p.kind, p.pointId, p.x, p.y, p.labelKey])).toEqual([
      ["camp", "lm_bs_waystone", 3.5, 3.5, "loc.world.respawn.camp"],
      ["respawn", "respawn_camp", 4, 2, "loc.world.respawn.camp"],
      ["respawn", "respawn_far", 15, 15, "loc.ui.map.site.respawn"],
      ["respawn", "respawn_nameless", 1, 1, "loc.ui.map.site.respawn"],
    ]);
  });

  it("已激活界碑用界碑名；出口带目的地图", () => {
    expect(points.find((p) => p.kind === "waystone")).toMatchObject({ pointId: "lm_bs_waystone", x: 110, y: 188, labelKey: "loc.world.landmark.bs_waystone" });
    expect(points.find((p) => p.kind === "exit")).toMatchObject({ pointId: "gate_bs_city", destMapId: "town01", labelKey: "loc.ui.map.site.exit" });
  });

  it("任务目标只取当前地图的；交付人站位单独一条", () => {
    const quests = points.filter((p) => p.kind === "quest");
    expect(quests.map((p) => [p.pointId, p.x, p.y, p.labelKey])).toEqual([
      ["mq201:o1", 50, 60, "loc.ui.map.point.quest"],
      ["mq201:submit", 100, 190, "loc.ui.map.site.quest_submit"],
    ]);
  });

  it("任务目标有已接任务的目标文案时用它当名字（列表不再只写“任务目标”）；查不到的照旧", () => {
    const keys = new Map([["mq201:o1", "loc.quest.obj.obj_mq201_o1"]]);
    const quests = regionPointsFromView(VIEW, bake, [], keys).filter((p) => p.kind === "quest");
    expect(quests.map((p) => [p.pointId, p.labelKey])).toEqual([
      ["mq201:o1", "loc.quest.obj.obj_mq201_o1"],
      ["mq201:submit", "loc.ui.map.site.quest_submit"],
    ]);
    const region = regionMapFromView(VIEW, bake, SHAPE, { x: 0, y: 0 }, [], keys);
    expect(region.points.find((p) => p.pointId === "mq201:o1")?.labelKey).toBe("loc.quest.obj.obj_mq201_o1");
  });

  it("视野里没激活的界碑另列，名字后标未激活；已在视图里的不重复", () => {
    const seen = [...INACTIVE, { landmarkId: "lm_bs_waystone", nameKey: "loc.world.landmark.bs_waystone", xMm: 110_000, yMm: 188_000, active: true }];
    const withSeen = regionPointsFromView(VIEW, bake, seen).filter((p) => p.kind === "waystone");
    expect(withSeen.map((p) => [p.pointId, p.inactive === true])).toEqual([["lm_bs_waystone", false], ["lm_cy_waystone", true]]);
    expect(pointLabel(withSeen[1]!)).toMatch(/（未激活）$/u);
  });
});

describe("服务端地图视图 → 世界地图", () => {
  const world = worldMapFromView(VIEW, "w02", ["w01", "w02"]);

  it("区域按视图顺序；含当前地图的区域标当前；未发现的只剩“未知”", () => {
    expect(shownRegions(world).map((r) => (r.known ? [r.region.regionId, r.region.current] : [r.regionId, "unknown"]))).toEqual([
      ["qingqiu", false],
      ["heishui", true],
      ["chiyan", "unknown"],
    ]);
  });

  it("不显示风险、关闭与容量", () => {
    for (const r of world.regions) {
      expect(r.risk).toBeNull();
      expect(r.closed).toBe(false);
      expect(r.load).toBeNull();
    }
  });

  it("区域下列本人已激活的界碑；没有费用，所以没有传送入口", () => {
    const hs = world.regions.find((r) => r.regionId === "heishui");
    expect(hs?.camps).toEqual([{ campId: "lm_bs_waystone", nameKey: "loc.world.landmark.bs_waystone", discovered: true, waystoneActive: true, costLingshi: null, current: false }]);
    expect(world.regions.find((r) => r.regionId === "qingqiu")?.camps).toEqual([]);
  });

  it("区域没有激活的界碑时不写“还没有到达营地”（主城本来没有界碑）", () => {
    expect(world.hideEmptyCamps).toBe(true);
  });

  it("示意图按已发现地图画", () => {
    expect(world.chart).toBeDefined();
  });
});

describe("服务端地图视图 → 区域地图与小地图", () => {
  it("区域地图标题取当前区域名，不带风险", () => {
    const region = regionMapFromView(VIEW, bake, SHAPE, { x: 1, y: 2, facingMdeg: 90 }, []);
    expect(region).toMatchObject({ regionId: "heishui", nameKey: "loc.world.region.heishui", risk: null, self: { x: 1, y: 2 }, facingMdeg: 90 });
    expect(region.points.length).toBeGreaterThan(0);
  });

  // 手绘区域底图按 map_id 登记（region-art.json）；服务端视图里 regionId 是区域 ID（heishui），不是地图 ID（实机 2026-12-29 底图没垫上）。
  it("区域地图带当前地图 ID（底图按它查），与区域 ID 分开", () => {
    const region = regionMapFromView(VIEW, bake, SHAPE, { x: 0, y: 0 }, []);
    expect(region).toMatchObject({ regionId: "heishui", mapId: "w02" });
  });

  it("当前地图不在任何区域时用地图名", () => {
    const region = regionMapFromView({ ...VIEW, mapId: "w09" }, bake, SHAPE, { x: 0, y: 0 }, []);
    expect(region).toMatchObject({ regionId: "w09", nameKey: "loc.world.map.w09" });
  });

  it("小地图：复活点不画（与营地重合），其余照画；未激活界碑也画", () => {
    const marks = minimapMarksFromView(VIEW, bake, INACTIVE);
    expect(marks.some((m) => m.kind === "respawn")).toBe(false);
    expect(marks.filter((m) => m.kind === "waystone")).toHaveLength(2);
    expect(marks.filter((m) => m.kind === "quest")).toHaveLength(2);
  });
});

describe("视野里的界碑实体", () => {
  it("只取界碑：界碑 ID、名称键、坐标与本人激活状态；同一张实体表给同一份结果", () => {
    const ent = (id: bigint, kind: EntityKind, over: object = {}) => [id, { id, kind, landmarkId: "", landmarkNameKey: "", waystoneActive: false, position: { xMm: 1, yMm: 2 }, ...over }] as const;
    const entities = new Map([ent(1n, EntityKind.MONSTER), ent(2n, EntityKind.WAYSTONE, { landmarkId: "lm_bs_waystone", landmarkNameKey: "loc.world.landmark.bs_waystone", waystoneActive: true, position: { xMm: 110_000, yMm: 188_000 } })]) as never;
    expect(seenWaystonesOf(entities)).toEqual([{ landmarkId: "lm_bs_waystone", nameKey: "loc.world.landmark.bs_waystone", xMm: 110_000, yMm: 188_000, active: true }]);
    expect(seenWaystonesOf(entities)).toBe(seenWaystonesOf(entities));
  });
});
