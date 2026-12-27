import { create } from "@bufbuild/protobuf";
import { describe, expect, it } from "vitest";
import { EntityKind } from "../../gen/shj/v1/common_types_pb";
import { MapSiteKind, MapViewSchema } from "../../gen/shj/v1/world_map_pb";
import { createWorldStore } from "./store";
import { appearance, snapshotEnvelope, TEST_PARAMS, updateEnvelope } from "./testing/fixtures";

// P2-C10 接 S07h（后端 2026-12-27）：界碑实体（kind WAYSTONE，外观 26/27/28）与地图视图（快照 15、事件 37，整份替换）。
const ev = (value: { case: string; value: unknown }) => ({ event: value }) as never;

function waystone(id: bigint, active: boolean) {
  const a = appearance(id, 110_000, 188_000);
  return { ...a, ref: { ...a.ref, kind: EntityKind.WAYSTONE }, hp: 0n, hpMax: 0n, landmarkId: "lm_bs_waystone", landmarkNameKey: "loc.world.landmark.bs_waystone", waystoneActive: active } as typeof a;
}

const view = (sites: number) =>
  create(MapViewSchema, {
    mapId: "w02",
    regions: [
      { regionId: "r_qh", discovered: true, nameKey: "loc.world.region.qh", mapIds: ["w01"], campLandmarkIds: [] },
      { regionId: "r_cy", discovered: false },
    ],
    sites: Array.from({ length: sites }, (_, i) => ({ kind: MapSiteKind.EXIT, siteId: `gate_${i}`, position: { xMm: 1000 * i, yMm: 2500 }, destMapId: "town01" })),
    waystones: [{ landmarkId: "lm_bs_waystone", nameKey: "loc.world.landmark.bs_waystone", mapId: "w02", regionId: "r_bs", position: { xMm: 110_000, yMm: 188_000 } }],
    questMarks: [{ questId: "q1", objectiveId: "o1", mapId: "w02", position: { xMm: 5000, yMm: 6000 }, submit: false }],
  });

describe("界碑实体", () => {
  it("带界碑 ID、名称键与本人激活状态", () => {
    const store = createWorldStore(TEST_PARAMS);
    store.applyEnvelope(snapshotEnvelope(100, [waystone(50n, false)]), 0);
    expect(store.get().entities.get(50n)).toMatchObject({ kind: EntityKind.WAYSTONE, landmarkId: "lm_bs_waystone", landmarkNameKey: "loc.world.landmark.bs_waystone", waystoneActive: false });
  });

  it("激活后服务端重发完整外观：按实体 ID 覆盖成已激活", () => {
    const store = createWorldStore(TEST_PARAMS);
    store.applyEnvelope(snapshotEnvelope(100, [waystone(50n, false)]), 0);
    store.applyEnvelope(updateEnvelope(101, { entered: [waystone(50n, true)] }), 50);
    expect(store.get().entities.get(50n)?.waystoneActive).toBe(true);
    expect(store.get().entities.size).toBe(1);
  });

  it("其他实体的界碑字段为空", () => {
    const store = createWorldStore(TEST_PARAMS);
    store.applyEnvelope(snapshotEnvelope(100, [appearance(7n)]), 0);
    expect(store.get().entities.get(7n)).toMatchObject({ landmarkId: "", landmarkNameKey: "", waystoneActive: false });
  });
});

describe("地图视图", () => {
  it("快照没带为 null", () => {
    const store = createWorldStore(TEST_PARAMS);
    store.applyEnvelope(snapshotEnvelope(100, []), 0);
    expect(store.get().mapView).toBeNull();
  });

  it("快照带的视图换成毫米数字坐标；未发现区域只有 ID", () => {
    const store = createWorldStore(TEST_PARAMS);
    store.applyEnvelope(snapshotEnvelope(100, [], { mapView: view(1) }), 0);
    const v = store.get().mapView;
    expect(v?.mapId).toBe("w02");
    expect(v?.regions).toEqual([
      { regionId: "r_qh", discovered: true, nameKey: "loc.world.region.qh", mapIds: ["w01"], campLandmarkIds: [] },
      { regionId: "r_cy", discovered: false, nameKey: "", mapIds: [], campLandmarkIds: [] },
    ]);
    expect(v?.sites).toEqual([{ kind: "exit", siteId: "gate_0", xMm: 0, yMm: 2500, destMapId: "town01" }]);
    expect(v?.waystones).toEqual([{ landmarkId: "lm_bs_waystone", nameKey: "loc.world.landmark.bs_waystone", mapId: "w02", regionId: "r_bs", position: { xMm: 110_000, yMm: 188_000 } }]);
    expect(v?.questMarks).toEqual([{ questId: "q1", objectiveId: "o1", mapId: "w02", xMm: 5000, yMm: 6000, submit: false }]);
  });

  it("地图不在本进程时界碑不带坐标：position 为 null", () => {
    const store = createWorldStore(TEST_PARAMS);
    const v = view(0);
    v.waystones[0]!.position = undefined;
    store.applyEnvelope(snapshotEnvelope(100, [], { mapView: v }), 0);
    expect(store.get().mapView?.waystones[0]?.position).toBeNull();
  });

  it("事件 map_view 整份替换", () => {
    const store = createWorldStore(TEST_PARAMS);
    store.applyEnvelope(snapshotEnvelope(100, [], { mapView: view(3) }), 0);
    store.applyEnvelope(updateEnvelope(101, { events: [ev({ case: "mapView", value: view(1) })] }), 10);
    expect(store.get().mapView?.sites.map((s) => s.siteId)).toEqual(["gate_0"]);
  });

  it("种类未知的地点丢掉，其余照收", () => {
    const store = createWorldStore(TEST_PARAMS);
    const v = view(1);
    v.sites.push({ ...v.sites[0]!, kind: MapSiteKind.UNSPECIFIED, siteId: "odd" }, { ...v.sites[0]!, kind: MapSiteKind.CAMP, siteId: "camp_1", destMapId: "" }, { ...v.sites[0]!, kind: MapSiteKind.WAYSTONE, siteId: "lm_bs_waystone", destMapId: "" }, { ...v.sites[0]!, kind: MapSiteKind.RESPAWN, siteId: "rp_1", destMapId: "" });
    store.applyEnvelope(snapshotEnvelope(100, [], { mapView: v }), 0);
    expect(store.get().mapView?.sites.map((s) => [s.kind, s.siteId])).toEqual([["exit", "gate_0"], ["camp", "camp_1"], ["waystone", "lm_bs_waystone"], ["respawn", "rp_1"]]);
  });

  it("新快照（换图）不带视图时清成 null，不留旧图的地点", () => {
    const store = createWorldStore(TEST_PARAMS);
    store.applyEnvelope(snapshotEnvelope(100, [], { mapView: view(2) }), 0);
    store.applyEnvelope(snapshotEnvelope(200, []), 10);
    expect(store.get().mapView).toBeNull();
  });
});
