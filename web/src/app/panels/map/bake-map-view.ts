// 服务端地图视图到达前（快照没带 map_view）的兜底：游戏页的地图窗口取当前地图的烘焙数据（P2-C10 世界接线）。
// 视图到了由 server-map-view.ts 换掉。
// 只用烘焙数据里有的：安全区当营地、复活点、区域出口（GATE）；界碑与任务目标没有数据就不画。
// 世界地图只知道当前区域，出口那边各是一个“未知区域”；没有费用与界碑状态，所以不会出现传送入口。
// 地图视图合同落地后由服务端视图换掉这里。
import gateDestinations from "./gate-destinations.json";
import { worldChartOf } from "./world-chart";
import type { BakedArea, BakedMap } from "../../../world/predict/bake-types";
import type { HudMapMark, HudMapShape } from "../hud/hud-types";
import { marksOf, shownPoints, type CampView, type RegionMapView, type RegionPoint, type RegionView, type WorldMapView } from "./map-model";

const MM_PER_M = 1000;
/** 区域出口的标记类型（data/maps 的 marker_type）。 */
const GATE = "GATE";

const m = (mm: number): number => mm / MM_PER_M;

interface Center {
  readonly x: number;
  readonly y: number;
}

function centerOf(zone: BakedArea): Center {
  const s = zone.shape;
  if (s.kind === "circle") return { x: m(s.xMm), y: m(s.yMm) };
  const n = Math.max(1, s.pointsMm.length);
  return { x: m(s.pointsMm.reduce((a, p) => a + p[0], 0) / n), y: m(s.pointsMm.reduce((a, p) => a + p[1], 0) / n) };
}

/** 点（毫米）在区域内：圆按半径；多边形按外接矩形（营地只用来找名字，够用）。 */
function contains(zone: BakedArea, xMm: number, yMm: number): boolean {
  const s = zone.shape;
  if (s.kind === "circle") return Math.hypot(xMm - s.xMm, yMm - s.yMm) <= s.radiusMm;
  const xs = s.pointsMm.map((p) => p[0]);
  const ys = s.pointsMm.map((p) => p[1]);
  return xMm >= Math.min(...xs) && xMm <= Math.max(...xs) && yMm >= Math.min(...ys) && yMm <= Math.max(...ys);
}

/** 营地的名字：安全区里第一个带名字的复活点（营地名），没有就用通用文案。 */
function campLabel(bake: BakedMap, zone: BakedArea): string {
  return bake.respawnPoints.find((r) => r.nameKey !== null && contains(zone, r.xMm, r.yMm))?.nameKey ?? "loc.ui.map.site.camp";
}

/** 某点所在营地（安全区）的名字：安全区里第一个带名字的复活点；不在任何安全区或没有名字为 null（服务端地图视图的营地用）。 */
export function campNameAt(bake: BakedMap, xMm: number, yMm: number): string | null {
  const zone = bake.safeZones.find((z) => contains(z, xMm, yMm));
  return zone === undefined ? null : (bake.respawnPoints.find((r) => r.nameKey !== null && contains(zone, r.xMm, r.yMm))?.nameKey ?? null);
}

/** 出口通往的地图：查传送门显示表（与 portals.yaml 同步，测试核对）。 */
const GATE_DEST: Readonly<Record<string, { readonly from: string; readonly to: string }>> = gateDestinations;
const destOf = (gateId: string): { readonly destMapId?: string } => {
  const dest = GATE_DEST[gateId];
  return dest === undefined ? {} : { destMapId: dest.to };
};

export function regionPointsOf(bake: BakedMap): readonly RegionPoint[] {
  const camps = bake.safeZones.map((z): RegionPoint => ({ pointId: z.id, kind: "camp", ...centerOf(z), labelKey: campLabel(bake, z) }));
  const respawns = bake.respawnPoints.map((r): RegionPoint => ({ pointId: r.id, kind: "respawn", x: m(r.xMm), y: m(r.yMm), labelKey: r.nameKey ?? "loc.ui.map.site.respawn" }));
  const exits = bake.markers.filter((k) => k.type === GATE).map((k): RegionPoint => ({ pointId: k.id, kind: "exit", x: m(k.xMm), y: m(k.yMm), labelKey: k.enabled ? "loc.ui.map.site.exit" : "loc.ui.map.site.exit_closed", ...destOf(k.id) }));
  return [...camps, ...respawns, ...exits];
}

const regionNameKey = (mapId: string): string => `loc.world.map.${mapId}`;

export function regionMapOf(bake: BakedMap, shape: HudMapShape, self: { readonly x: number; readonly y: number; readonly facingMdeg?: number }): RegionMapView {
  return {
    regionId: bake.mapId,
    mapId: bake.mapId,
    nameKey: regionNameKey(bake.mapId),
    risk: null,
    shape,
    self: { x: self.x, y: self.y },
    facingMdeg: self.facingMdeg ?? 0,
    points: regionPointsOf(bake),
  };
}

// 风险没有数据来源前不显示、不放占位（总指挥 2026-12-27，原先主城按“安全”、野外按“普通野外”）。

export function worldMapOf(bake: BakedMap, discoveredMapIds: readonly string[] = []): WorldMapView {
  const camps = bake.safeZones.map((z): CampView => ({ campId: z.id, nameKey: campLabel(bake, z), discovered: true, waystoneActive: false, costLingshi: null, current: false }));
  const current: RegionView = { regionId: bake.mapId, discovered: true, nameKey: regionNameKey(bake.mapId), risk: null, closed: false, load: null, current: true, camps };
  // 已发现的其他地图（服务端下发，f84e2ace）：名字与风险已知，营地要地图视图合同才有，先不列。
  const others = discoveredMapIds
    .filter((id) => id !== bake.mapId)
    .map((id): RegionView => ({ regionId: id, discovered: true, nameKey: regionNameKey(id), risk: null, closed: false, load: null, current: false, camps: [] }));
  return { regions: [current, ...others], chart: worldChartOf(bake.mapId, discoveredMapIds) };
}

/** HUD 小地图的地点标记：与区域地图同一份白名单；复活点与营地重合，小地图上不另画（与样张一致）。 */
export function minimapMarksOf(bake: BakedMap): readonly HudMapMark[] {
  return marksOf(shownPoints(regionPointsOf(bake))).filter((k) => k.kind !== "respawn");
}
