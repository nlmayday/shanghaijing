import { describe, expect, it, vi } from "vitest";
import { EntityKind } from "../gen/shj/v1/common_types_pb";
import type { MapViewState } from "../state/world/map-view";
import type { WorldState } from "../state/world/types";
import type { BakedMap } from "./predict/bake-types";
import { minimapMarksFor, watchMinimapMarks } from "./minimap-marks";

// P2-C10 接 S07h：HUD 小地图的地点有服务端地图视图就按视图（营地、已激活界碑、出口、任务目标，加视野里未激活的界碑），
// 视图没到或还是上一张图的视图时按烘焙数据。视图或视野界碑变了才重算。
const bake = (mapId: string): BakedMap =>
  ({ mapId, safeZones: [{ id: "safe", shape: { kind: "circle", xMm: 4000, yMm: 4000, radiusMm: 3000 } }], respawnPoints: [], markers: [] }) as unknown as BakedMap;

const view: MapViewState = {
  mapId: "w02",
  regions: [],
  sites: [{ kind: "exit", siteId: "g", xMm: 1000, yMm: 2000, destMapId: "town01" }],
  waystones: [],
  questMarks: [{ questId: "q", objectiveId: "o", mapId: "w02", xMm: 3000, yMm: 3000, submit: false }],
};

const state = (mapView: MapViewState | null, entities: WorldState["entities"] = new Map()) => ({ mapView, entities }) as unknown as WorldState;

describe("小地图地点", () => {
  it("有本图的视图按视图", () => {
    expect(minimapMarksFor(state(view), bake("w02")).map((m) => m.kind)).toEqual(["exit", "quest"]);
  });

  // 试验场实例（w02#r1）用 w02 的烘焙：视图的地图 ID 带后缀也算本图。
  it("视图的地图 ID 带 #rN 后缀：仍按本图的视图", () => {
    expect(minimapMarksFor(state({ ...view, mapId: "w02#r1" }), bake("w02")).map((m) => m.kind)).toContain("exit");
  });

  it("没有视图或视图是别的图：按烘焙数据", () => {
    expect(minimapMarksFor(state(null), bake("w02")).map((m) => m.kind)).toEqual(["camp"]);
    expect(minimapMarksFor(state(view), bake("w01")).map((m) => m.kind)).toEqual(["camp"]);
  });

  it("视野里未激活的界碑也画", () => {
    const stone = { kind: EntityKind.WAYSTONE, landmarkId: "lm", landmarkNameKey: "k", waystoneActive: false, position: { xMm: 5000, yMm: 5000 } };
    expect(minimapMarksFor(state(view, new Map([[9n, stone]]) as never), bake("w02")).map((m) => m.kind)).toContain("waystone");
  });
});

describe("小地图地点的刷新", () => {
  it("视图或实体表换了才通知；其余 tick 不通知", () => {
    let s = state(null);
    const listeners: (() => void)[] = [];
    const store = { get: () => s, subscribe: (l: () => void) => (listeners.push(l), () => undefined) };
    const onMarks = vi.fn();
    watchMinimapMarks(store, () => bake("w02"), onMarks);
    const tick = () => listeners.forEach((l) => l());
    tick();
    expect(onMarks).not.toHaveBeenCalled();
    s = state(view, s.entities);
    tick();
    tick();
    expect(onMarks).toHaveBeenCalledTimes(1);
    expect(onMarks.mock.calls[0]?.[0].map((m: { kind: string }) => m.kind)).toEqual(["exit", "quest"]);
  });
});
