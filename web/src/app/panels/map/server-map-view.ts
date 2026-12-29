// 服务端地图视图（P2-S07h MapView）→ 地图窗口与小地图的视图模型（P2-C10）。
// 只搬服务端给的：营地、本人已激活的界碑、出口、复活点、任务目标；视野里看得见、还没激活的界碑由界碑实体补上（标“未激活”）。
// 风险、关闭、容量视图里没有：不显示、不放占位（总指挥 2026-12-27）。界碑不是传送入口（ISS-281），所以没有费用、不出传送按钮。
// 营地与复活点的名字视图不带：营地（site_id 是界碑 ID）取所在安全区里带名字的复活点，复活点按烘焙数据里同 ID 的取。
import { EntityKind } from "../../../gen/shj/v1/common_types_pb";
import type { WorldEntity } from "../../../state/world/types";
import type { MapQuestMarkState, MapSiteState, MapViewState } from "../../../state/world/map-view";
import type { BakedMap } from "../../../world/predict/bake-types";
import type { HudMapMark, HudMapShape } from "../hud/hud-types";
import { marksOf, shownPoints, type CampView, type RegionMapView, type RegionPoint, type RegionView, type WorldMapView } from "./map-model";
import { worldChartOf } from "./world-chart";
import { campNameAt } from "./bake-map-view";

const MM_PER_M = 1000;
const m = (mm: number): number => mm / MM_PER_M;

/** 视野里的界碑实体（坐标毫米，active 是服务端按本人给的激活状态）。 */
export interface SeenWaystone {
  readonly landmarkId: string;
  readonly nameKey: string;
  readonly xMm: number;
  readonly yMm: number;
  readonly active: boolean;
}

let seenIn: ReadonlyMap<bigint, WorldEntity> | null = null;
let seenOut: readonly SeenWaystone[] = [];

/** 实体表里的界碑；同一张表（状态不可变）只算一次。 */
export function seenWaystonesOf(entities: ReadonlyMap<bigint, WorldEntity>): readonly SeenWaystone[] {
  if (entities === seenIn) return seenOut;
  const out: SeenWaystone[] = [];
  for (const e of entities.values()) {
    if (e.kind === EntityKind.WAYSTONE) out.push({ landmarkId: e.landmarkId, nameKey: e.landmarkNameKey, xMm: e.position.xMm, yMm: e.position.yMm, active: e.waystoneActive });
  }
  seenIn = entities;
  seenOut = out;
  return out;
}

function respawnName(bake: BakedMap, id: string): string | null {
  return bake.respawnPoints.find((r) => r.id === id)?.nameKey ?? null;
}

function sitePoint(view: MapViewState, bake: BakedMap, s: MapSiteState): RegionPoint {
  const at = { pointId: s.siteId, kind: s.kind, x: m(s.xMm), y: m(s.yMm) };
  switch (s.kind) {
    case "camp":
      return { ...at, labelKey: campNameAt(bake, s.xMm, s.yMm) ?? "loc.ui.map.site.camp" };
    case "waystone":
      return { ...at, labelKey: view.waystones.find((w) => w.landmarkId === s.siteId)?.nameKey ?? "loc.ui.map.point.waystone" };
    case "exit":
      return { ...at, labelKey: "loc.ui.map.site.exit", ...(s.destMapId === "" ? {} : { destMapId: s.destMapId }) };
    case "respawn":
      return { ...at, labelKey: respawnName(bake, s.siteId) ?? "loc.ui.map.site.respawn" };
  }
}

/** 已接任务的目标文案键，键为“任务 ID:目标 ID”（任务日志里的 descKey）；查不到的标记写通用的“任务目标”。 */
export type ObjectiveKeys = ReadonlyMap<string, string>;
const NO_OBJECTIVE_KEYS: ObjectiveKeys = new Map();

function questPoint(q: MapQuestMarkState, objectiveKeys: ObjectiveKeys): RegionPoint {
  const pointId = `${q.questId}:${q.objectiveId}`;
  return q.submit
    ? { pointId: `${q.questId}:submit`, kind: "quest", x: m(q.xMm), y: m(q.yMm), labelKey: "loc.ui.map.site.quest_submit" }
    : { pointId, kind: "quest", x: m(q.xMm), y: m(q.yMm), labelKey: objectiveKeys.get(pointId) ?? "loc.ui.map.point.quest" };
}

export function regionPointsFromView(view: MapViewState, bake: BakedMap, seen: readonly SeenWaystone[], objectiveKeys: ObjectiveKeys = NO_OBJECTIVE_KEYS): readonly RegionPoint[] {
  const sites = view.sites.map((s) => sitePoint(view, bake, s));
  const listed = new Set(view.sites.filter((s) => s.kind === "waystone").map((s) => s.siteId));
  const inactive = seen
    .filter((w) => !w.active && !listed.has(w.landmarkId))
    .map((w): RegionPoint => ({ pointId: w.landmarkId, kind: "waystone", x: m(w.xMm), y: m(w.yMm), labelKey: w.nameKey, inactive: true }));
  const quests = view.questMarks.filter((q) => q.mapId === view.mapId).map((q) => questPoint(q, objectiveKeys));
  return [...sites, ...inactive, ...quests];
}

const regionOfMap = (view: MapViewState, mapId: string) => view.regions.find((r) => r.mapIds.includes(mapId));

/** 当前地图属于视图里的某个区域（ISS-372：不在任何区域时地图窗口退回世界页）。 */
export const inAnyRegion = (view: MapViewState): boolean => regionOfMap(view, view.mapId) !== undefined;

export function worldMapFromView(view: MapViewState, currentMapId: string, discoveredMapIds: readonly string[]): WorldMapView {
  const regions = view.regions.map((r): RegionView => {
    const camps = view.waystones
      .filter((w) => w.regionId === r.regionId)
      .map((w): CampView => ({ campId: w.landmarkId, nameKey: w.nameKey, discovered: true, waystoneActive: true, costLingshi: null, current: false }));
    return { regionId: r.regionId, discovered: r.discovered, nameKey: r.nameKey, risk: null, closed: false, load: null, current: r.mapIds.includes(currentMapId), camps };
  });
  return { regions, chart: worldChartOf(currentMapId, discoveredMapIds), hideEmptyCamps: true };
}

export function regionMapFromView(view: MapViewState, bake: BakedMap, shape: HudMapShape, self: { readonly x: number; readonly y: number; readonly facingMdeg?: number }, seen: readonly SeenWaystone[], objectiveKeys: ObjectiveKeys = NO_OBJECTIVE_KEYS): RegionMapView {
  const region = regionOfMap(view, view.mapId);
  return {
    regionId: region?.regionId ?? view.mapId,
    mapId: view.mapId,
    nameKey: region?.nameKey ?? `loc.world.map.${view.mapId}`,
    risk: null,
    shape,
    self: { x: self.x, y: self.y },
    facingMdeg: self.facingMdeg ?? 0,
    points: regionPointsFromView(view, bake, seen, objectiveKeys),
  };
}

/** HUD 小地图：与区域地图同一份白名单；复活点与营地重合，不另画。 */
export function minimapMarksFromView(view: MapViewState, bake: BakedMap, seen: readonly SeenWaystone[]): readonly HudMapMark[] {
  return marksOf(shownPoints(regionPointsFromView(view, bake, seen))).filter((k) => k.kind !== "respawn");
}
