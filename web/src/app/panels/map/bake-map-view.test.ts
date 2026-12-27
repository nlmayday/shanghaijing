import { describe, expect, it } from "vitest";
import { parseBakedMap } from "../../../world/predict/bake-map";
import { readSampleJson } from "../../../world/predict/testing";
import { mapShapeOf } from "../../../world/hud-source";
import { minimapMarksOf, regionMapOf, regionPointsOf, worldMapOf } from "./bake-map-view";
import { shownPoints, shownRegions } from "./map-model";

// P2-C10 世界接线（地图视图合同之前）：区域地图与世界地图取当前地图的烘焙数据。
// 样例地图：多边形安全区 safe_camp（1–6 米见方，内有复活点 respawn_camp）、圆形安全区 safe_shrine；
// 这里另加两个区域出口（GATE）、一个带名字的复活点，以及不该画的精英、首领、撤离点、地标。
const raw = readSampleJson("expected.bake.json") as Record<string, unknown>;
const bake = parseBakedMap({
  ...raw,
  markers: [
    { id: "gate_w", marker_type: "GATE", x_mm: 500, y_mm: 9000, radius_mm: 1000, enabled: false },
    { id: "gate_e", marker_type: "GATE", x_mm: 19500, y_mm: 9000, radius_mm: 1000, enabled: true },
    { id: "elite_e", marker_type: "ELITE", x_mm: 17000, y_mm: 18000, radius_mm: 1500, enabled: true },
    { id: "boss", marker_type: "BOSS_ARENA", x_mm: 15000, y_mm: 15000, radius_mm: 1500, enabled: true },
    { id: "ex", marker_type: "EXTRACTION", x_mm: 10000, y_mm: 18000, radius_mm: 1500, enabled: true },
    { id: "lm", marker_type: "LANDMARK", x_mm: 12000, y_mm: 12000, radius_mm: 1500, enabled: true },
  ],
  respawn_points: [
    { id: "respawn_camp", x_mm: 4000, y_mm: 2000, name_key: "loc.world.respawn.camp" },
    { id: "respawn_far", x_mm: 15000, y_mm: 15000 },
  ],
});

describe("烘焙数据 → 区域地点", () => {
  const points = regionPointsOf(bake);

  it("营地：每个安全区一个，位置在安全区中心；安全区里有带名字的复活点时用它的名字", () => {
    const camps = points.filter((p) => p.kind === "camp");
    expect(camps.map((p) => [p.pointId, p.x, p.y, p.labelKey])).toEqual([
      ["safe_camp", 3.5, 3.5, "loc.world.respawn.camp"],
      ["safe_shrine", 17, 4, "loc.ui.map.site.camp"],
    ]);
  });

  it("复活点：名字文案键取烘焙数据，没有名字用通用文案", () => {
    expect(points.filter((p) => p.kind === "respawn").map((p) => [p.pointId, p.x, p.y, p.labelKey])).toEqual([
      ["respawn_camp", 4, 2, "loc.world.respawn.camp"],
      ["respawn_far", 15, 15, "loc.ui.map.site.respawn"],
    ]);
  });

  it("出口：只取区域出口（GATE）", () => {
    expect(points.filter((p) => p.kind === "exit").map((p) => [p.pointId, p.x, p.y, p.labelKey])).toEqual([
      // 数据里未开放的出口标“未开放”（总指挥 2026-12-02）。
      ["gate_w", 0.5, 9, "loc.ui.map.site.exit_closed"],
      ["gate_e", 19.5, 9, "loc.ui.map.site.exit"],
    ]);
  });

  it("精英、首领、撤离点、地标都不出现；没有界碑与任务目标数据就不画", () => {
    expect(points.map((p) => p.kind).filter((k) => !["camp", "respawn", "exit"].includes(k))).toEqual([]);
    expect(shownPoints(points)).toHaveLength(points.length);
  });
});

describe("区域地图视图", () => {
  it("当前地图的形状、名称、自己的位置与朝向、白名单地点", () => {
    const shape = mapShapeOf(bake, false);
    const view = regionMapOf(bake, shape, { x: 5, y: 6, facingMdeg: 90000 });
    expect(view.regionId).toBe(bake.mapId);
    expect(view.nameKey).toBe(`loc.world.map.${bake.mapId}`);
    expect(view.shape).toBe(shape);
    expect(view.self).toEqual({ x: 5, y: 6 });
    expect(view.facingMdeg).toBe(90000);
    expect(view.points).toEqual(regionPointsOf(bake));
  });

  it("没有朝向时按 0", () => {
    expect(regionMapOf(bake, mapShapeOf(bake, false), { x: 1, y: 1 }).facingMdeg).toBe(0);
  });
});

describe("世界地图视图（合同之前只知道当前区域）", () => {
  const world = worldMapOf(bake);
  const shown = shownRegions(world);

  it("当前区域已发现、标“当前所在”，营地取安全区；人数档位没有数据不显示", () => {
    const cur = shown[0];
    expect(cur?.known).toBe(true);
    if (cur?.known !== true) return;
    expect(cur.region.regionId).toBe(bake.mapId);
    expect(cur.region.current).toBe(true);
    expect(cur.region.load).toBeNull();
    expect(cur.region.camps.map((c) => c.campId)).toEqual(["safe_camp", "safe_shrine"]);
  });

  it("没有已发现地图时只有当前区域一张卡片；未知区域画在示意图的云雾里，不再列“未知区域”卡片", () => {
    expect(shown.map((r) => r.known)).toEqual([true]);
    expect(world.chart?.nodes.filter((n) => !n.known).length).toBeGreaterThan(0);
  });

  it("没有任何传送入口（传送合同未落地：营地无费用、界碑未激活）", () => {
    for (const r of world.regions) for (const c of r.camps) expect(c.costLingshi).toBeNull();
  });
});

describe("烘焙数据 → HUD 小地图标记（P2-C10 小地图：营地、界碑、区域出口、任务目标）", () => {
  it("营地与区域出口按位置画出；复活点与营地重合不另画；精英、首领、撤离点、地标不画", () => {
    expect(minimapMarksOf(bake)).toEqual([
      { x: 3.5, y: 3.5, kind: "camp" },
      { x: 17, y: 4, kind: "camp" },
      { x: 0.5, y: 9, kind: "exit" },
      { x: 19.5, y: 9, kind: "exit" },
    ]);
  });
});

describe("区域出口写明通往哪里（界面改造第五步）", () => {
  it("出口按传送门表带上目的地图；表里没有的出口不带", () => {
    const withPortal = parseBakedMap({ ...raw, markers: [{ id: "gate_bs_city", marker_type: "GATE", x_mm: 10000, y_mm: 19500, radius_mm: 1000, enabled: true }, { id: "gate_e", marker_type: "GATE", x_mm: 19500, y_mm: 9000, radius_mm: 1000, enabled: true }] });
    const exits = regionPointsOf(withPortal).filter((p) => p.kind === "exit");
    expect(exits.find((p) => p.pointId === "gate_bs_city")?.destMapId).toBe("town01");
    expect(exits.find((p) => p.pointId === "gate_e")?.destMapId).toBeUndefined();
  });
});

describe("世界地图卡片列出已发现的区域（后端 f84e2ace）", () => {
  it("当前区域之外，已发现的地图也各有一张已知卡片（营地未知不列）；示意图同步标已知", () => {
    const world = worldMapOf(bake, ["town01"]);
    const known = shownRegions(world).filter((r) => r.known).map((r) => (r.known ? r.region.regionId : ""));
    expect(known).toEqual([bake.mapId, "town01"]);
    expect(world.chart?.nodes.find((n) => n.mapId === "town01")?.known).toBe(true);
  });
});

// 总指挥 2026-12-27：风险没有数据来源前不显示、不放占位（原先野外按“普通野外”、主城按“安全”）。
describe("烘焙兜底不带风险", () => {
  it("世界地图与区域地图的风险都为 null", () => {
    expect(worldMapOf(bake, ["town01"]).regions.map((r) => r.risk)).toEqual([null, null]);
    expect(regionMapOf(bake, mapShapeOf(bake, false), { x: 0, y: 0 }).risk).toBeNull();
  });
});
