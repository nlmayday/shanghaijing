// 寻路数据源：把烘焙产物的阻挡边表还原成 P0 navgrid.ts 吃的多边形（米）。
// 寻路只为生成意图；站立与穿越的最终判定仍是 bake-map.ts 的整数边表，路径要用 verifyPath 复核。
import type { Shape, Site, WhiteboxMap, Zone, ZoneKind } from "../map";
import { isSegmentBlocked } from "./bake-map";
import type { BakedArea, BakedMap, BakedMarker, BakedShape } from "./bake-types";

const MM_PER_M = 1000;

export function whiteboxFromBake(map: BakedMap, spawnMm: { xMm: number; yMm: number }): WhiteboxMap {
  return {
    id: map.mapId,
    unit: "m",
    bounds: { width: map.widthMm / MM_PER_M, height: map.heightMm / MM_PER_M },
    cameraZoom: map.cameraZoom,
    spawn: { x: spawnMm.xMm / MM_PER_M, y: spawnMm.yMm / MM_PER_M },
    blockers: map.blockers.map((b) => ({ id: b.id, polygon: b.edges.map((e) => [e[0] / MM_PER_M, e[1] / MM_PER_M] as const) })),
    zones: [...circles(map.safeZones, "safe"), ...circles(map.spawnCircles, "spawn")],
    cameraZones: map.cameraZones.map((z) => ({ id: z.id, zoom: z.zoom, shape: shapeM(z.shape) })),
    zonePolygons: map.safeZones.flatMap((z) => (z.shape.kind === "polygon" ? [{ id: z.id, kind: "safe" as const, polygon: polygonM(z.shape.pointsMm) }] : [])),
    landmarks: [],
    sites: sitesOf(map.markers),
  };
}

/** 画成地点圈的标记类型（data/maps 的 marker_type → 圈的种类）。 */
const SITE_KINDS: Readonly<Record<string, Site["kind"]>> = { ELITE: "elite", BOSS_ARENA: "boss", GATE: "portal" };

/** 启用的精英点、妖王场地、区域出口标记 → 地点圈（米）；停用的、其他类型、没有半径的不画。 */
export function sitesOf(markers: readonly BakedMarker[]): Site[] {
  return markers.flatMap((m) => {
    const kind = SITE_KINDS[m.type];
    return kind === undefined || !m.enabled || m.radiusMm <= 0 ? [] : [{ id: m.id, kind, x: m.xMm / MM_PER_M, y: m.yMm / MM_PER_M, r: m.radiusMm / MM_PER_M }];
  });
}

const polygonM = (pts: readonly (readonly [number, number])[]): (readonly [number, number])[] => pts.map(([x, y]) => [x / MM_PER_M, y / MM_PER_M] as const);

function shapeM(s: BakedShape): Shape {
  return s.kind === "circle"
    ? { kind: "circle", x: s.xMm / MM_PER_M, y: s.yMm / MM_PER_M, r: s.radiusMm / MM_PER_M }
    : { kind: "polygon", points: polygonM(s.pointsMm) };
}

function circles(areas: readonly BakedArea[], kind: ZoneKind): Zone[] {
  return areas.flatMap((a) => (a.shape.kind === "circle" ? [{ id: a.id, kind, x: a.shape.xMm / MM_PER_M, y: a.shape.yMm / MM_PER_M, r: a.shape.radiusMm / MM_PER_M }] : []));
}

/** 从 from 起依次经过路点，每一段都不被挡才算通过（整数毫米边表判定）。 */
export function verifyPath(map: BakedMap, from: { xMm: number; yMm: number }, waypoints: readonly { xMm: number; yMm: number }[]): boolean {
  let cur = from;
  for (const w of waypoints) {
    if (isSegmentBlocked(map, cur.xMm, cur.yMm, w.xMm, w.yMm)) return false;
    cur = w;
  }
  return true;
}
