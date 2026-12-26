// 烘焙产物 map.bake.json 的客户端读取与判定（data/maps/README.md §4、§4.5）。
// 站立与穿越判定全用整数毫米和边表，与服务端同一条规则；网格只给寻路用。
import { parseGround } from "./bake-ground";
import type { BakedArea, BakedBlocker, BakedMap, BakedMarker, BakedProp, BakedRespawnPoint, BakedSpawnCircle, Edge } from "./bake-types";

type Raw = Record<string, unknown>;

function field(o: Raw, key: string, what: string): unknown {
  if (!(key in o)) throw new Error(`bake: ${what}.${key} missing`);
  return o[key];
}

function int(v: unknown, what: string): number {
  if (typeof v !== "number" || !Number.isInteger(v)) throw new Error(`bake: ${what} is not an integer`);
  return v;
}

function str(v: unknown, what: string): string {
  if (typeof v !== "string") throw new Error(`bake: ${what} is not a string`);
  return v;
}

function obj(v: unknown, what: string): Raw {
  if (typeof v !== "object" || v === null || Array.isArray(v)) throw new Error(`bake: ${what} is not an object`);
  return v as Raw;
}

function list(v: unknown, what: string): readonly unknown[] {
  if (!Array.isArray(v)) throw new Error(`bake: ${what} is not an array`);
  return v;
}

function parseBlocker(raw: unknown, i: number): BakedBlocker {
  const what = `blockers[${i}]`;
  const o = obj(raw, what);
  const bbox = list(field(o, "bbox_mm", what), `${what}.bbox_mm`).map((n, k) => int(n, `${what}.bbox_mm[${k}]`));
  const edges: Edge[] = list(field(o, "edges_mm", what), `${what}.edges_mm`).map((e, k) => {
    const q = list(e, `${what}.edges_mm[${k}]`).map((n) => int(n, `${what}.edges_mm[${k}]`));
    if (q.length !== 4) throw new Error(`bake: ${what}.edges_mm[${k}] needs 4 numbers`);
    return [q[0] ?? 0, q[1] ?? 0, q[2] ?? 0, q[3] ?? 0];
  });
  if (bbox.length !== 4 || edges.length < 3) throw new Error(`bake: ${what} malformed`);
  return { id: str(field(o, "id", what), `${what}.id`), minX: bbox[0] ?? 0, minY: bbox[1] ?? 0, maxX: bbox[2] ?? 0, maxY: bbox[3] ?? 0, edges };
}

function requiredNumber(v: unknown, what: string): number {
  if (typeof v !== "number" || !Number.isFinite(v)) throw new Error(`bake: ${what} is not a number`);
  return v;
}

function optionalNumber(v: unknown, what: string): number | undefined {
  return v === undefined ? undefined : requiredNumber(v, what);
}

function optionalList(o: Raw, key: string): readonly unknown[] {
  return key in o ? list(o[key], key) : [];
}

/** `{id, circle_mm | polygon_mm}` 的区域。 */
function parseArea(raw: unknown, what: string): BakedArea {
  const o = obj(raw, what);
  const id = str(field(o, "id", what), `${what}.id`);
  if ("circle_mm" in o) {
    const c = obj(o["circle_mm"], `${what}.circle_mm`);
    return { id, shape: { kind: "circle", xMm: int(c["x_mm"], `${what}.x_mm`), yMm: int(c["y_mm"], `${what}.y_mm`), radiusMm: int(c["radius_mm"], `${what}.radius_mm`) } };
  }
  const pointsMm = list(field(o, "polygon_mm", what), `${what}.polygon_mm`).map((p, k) => {
    const q = list(p, `${what}.polygon_mm[${k}]`);
    return [int(q[0], `${what}.polygon_mm[${k}][0]`), int(q[1], `${what}.polygon_mm[${k}][1]`)] as const;
  });
  return { id, shape: { kind: "polygon", pointsMm } };
}

function parseSpawnCircle(raw: unknown, i: number): BakedSpawnCircle {
  const what = `spawn_circles[${i}]`;
  const o = obj(raw, what);
  const devOnly = o["dev_only"];
  if (devOnly !== undefined && typeof devOnly !== "boolean") throw new Error(`bake: ${what}.dev_only is not a boolean`);
  return {
    id: str(o["id"], `${what}.id`),
    shape: { kind: "circle", xMm: int(o["x_mm"], `${what}.x_mm`), yMm: int(o["y_mm"], `${what}.y_mm`), radiusMm: int(o["radius_mm"], `${what}.radius_mm`) },
    devOnly: devOnly === true,
  };
}

function parseMarker(raw: unknown, i: number): BakedMarker {
  const what = `markers[${i}]`;
  const o = obj(raw, what);
  const enabled = o["enabled"];
  if (enabled !== undefined && typeof enabled !== "boolean") throw new Error(`bake: ${what}.enabled is not a boolean`);
  const art = o["art_id"];
  return {
    id: str(o["id"], `${what}.id`),
    type: str(o["marker_type"], `${what}.marker_type`),
    xMm: int(o["x_mm"], `${what}.x_mm`),
    yMm: int(o["y_mm"], `${what}.y_mm`),
    radiusMm: o["radius_mm"] === undefined ? 0 : int(o["radius_mm"], `${what}.radius_mm`),
    enabled: enabled !== false,
    artId: art === undefined ? null : str(art, `${what}.art_id`),
  };
}

function parseProp(raw: unknown, i: number): BakedProp {
  const what = `props[${i}]`;
  const o = obj(raw, what);
  const mirror = o["mirror"];
  if (mirror !== undefined && typeof mirror !== "boolean") throw new Error(`bake: ${what}.mirror is not a boolean`);
  return {
    id: str(o["id"], `${what}.id`),
    artId: str(o["art_id"], `${what}.art_id`),
    xMm: int(o["x_mm"], `${what}.x_mm`),
    yMm: int(o["y_mm"], `${what}.y_mm`),
    mirror: mirror === true,
  };
}

function parseRespawn(raw: unknown, i: number): BakedRespawnPoint {
  const what = `respawn_points[${i}]`;
  const o = obj(raw, what);
  const name = o["name_key"];
  return {
    id: str(o["id"], `${what}.id`),
    xMm: int(o["x_mm"], `${what}.x_mm`),
    yMm: int(o["y_mm"], `${what}.y_mm`),
    nameKey: name === undefined ? null : str(name, `${what}.name_key`),
  };
}

/** 解析烘焙产物。结构不对抛错，错误信息带字段路径；不退回任何默认地图。 */
export function parseBakedMap(raw: unknown): BakedMap {
  const o = obj(raw, "bake");
  const size = obj(field(o, "size_mm", "bake"), "size_mm");
  const grid = obj(field(o, "grid", "bake"), "grid");
  const walkable = list(field(grid, "walkable", "grid"), "grid.walkable").map((r, i) => str(r, `grid.walkable[${i}]`));
  const cellMm = int(field(grid, "cell_mm", "grid"), "grid.cell_mm");
  return {
    mapId: str(field(o, "map_id", "bake"), "map_id"),
    navmeshVersion: int(field(o, "navmesh_version", "bake"), "navmesh_version"),
    contentHash: str(field(o, "content_hash", "bake"), "content_hash"),
    widthMm: int(field(size, "x_mm", "size_mm"), "size_mm.x_mm"),
    heightMm: int(field(size, "y_mm", "size_mm"), "size_mm.y_mm"),
    cellMm,
    cols: int(field(grid, "cols", "grid"), "grid.cols"),
    rows: int(field(grid, "rows", "grid"), "grid.rows"),
    walkable,
    blockers: list(field(o, "blockers", "bake"), "blockers").map(parseBlocker),
    cameraZoom: optionalNumber(o["camera_zoom"], "camera_zoom") ?? 1,
    cameraZones: optionalList(o, "camera_zones").map((z, i) => ({ ...parseArea(z, `camera_zones[${i}]`), zoom: requiredNumber(obj(z, "zone")["zoom"], `camera_zones[${i}].zoom`) })),
    safeZones: optionalList(o, "safe_zones").map((z, i) => parseArea(z, `safe_zones[${i}]`)),
    spawnCircles: optionalList(o, "spawn_circles")
      .filter((z) => obj(z, "spawn_circle")["enabled"] !== false)
      .map((z, i) => parseSpawnCircle(z, i)),
    spawnPoints: optionalList(o, "spawn_points").map((z, i) => ({
      id: str(obj(z, `spawn_points[${i}]`)["id"], `spawn_points[${i}].id`),
      xMm: int(obj(z, "spawn_point")["x_mm"], `spawn_points[${i}].x_mm`),
      yMm: int(obj(z, "spawn_point")["y_mm"], `spawn_points[${i}].y_mm`),
    })),
    markers: optionalList(o, "markers").map(parseMarker),
    props: optionalList(o, "props").map(parseProp),
    respawnPoints: optionalList(o, "respawn_points").map(parseRespawn),
    ground: parseGround(o["ground"]),
  };
}

function cross(ax: number, ay: number, bx: number, by: number, px: number, py: number): number {
  return (bx - ax) * (py - ay) - (by - ay) * (px - ax);
}

function onEdge(e: Edge, x: number, y: number): boolean {
  const [x1, y1, x2, y2] = e;
  return cross(x1, y1, x2, y2, x, y) === 0 && x >= Math.min(x1, x2) && x <= Math.max(x1, x2) && y >= Math.min(y1, y2) && y <= Math.max(y1, y2);
}

/** 点在阻挡内部或边上：边上直接算，其余按向东射线的奇偶规则。 */
function insideOrOn(b: BakedBlocker, x: number, y: number): boolean {
  if (x < b.minX || x > b.maxX || y < b.minY || y > b.maxY) return false;
  let inside = false;
  for (const e of b.edges) {
    if (onEdge(e, x, y)) return true;
    const [ax, ay, bx, by] = e;
    if (ay > y === by > y) continue;
    const lhs = (x - ax) * (by - ay);
    const rhs = (y - ay) * (bx - ax);
    if (by > ay ? lhs < rhs : lhs > rhs) inside = !inside;
  }
  return inside;
}

export function isStandable(map: BakedMap, x: number, y: number): boolean {
  if (x < 0 || y < 0 || x > map.widthMm || y > map.heightMm) return false;
  return !map.blockers.some((b) => insideOrOn(b, x, y));
}

function sign(n: number): number {
  return n > 0 ? 1 : n < 0 ? -1 : 0;
}

/** 闭线段相交：含端点落在边上、擦过顶点、共线重叠。 */
function segmentsTouch(ax: number, ay: number, bx: number, by: number, e: Edge): boolean {
  const [cx, cy, dx, dy] = e;
  const d1 = sign(cross(ax, ay, bx, by, cx, cy));
  const d2 = sign(cross(ax, ay, bx, by, dx, dy));
  const d3 = sign(cross(cx, cy, dx, dy, ax, ay));
  const d4 = sign(cross(cx, cy, dx, dy, bx, by));
  if (d1 * d2 < 0 && d3 * d4 < 0) return true;
  const seg: Edge = [ax, ay, bx, by];
  return (d1 === 0 && onEdge(seg, cx, cy)) || (d2 === 0 && onEdge(seg, dx, dy)) || (d3 === 0 && onEdge(e, ax, ay)) || (d4 === 0 && onEdge(e, bx, by));
}

/** 线段被挡：任一端点不可站立，或与任一阻挡边相交（边界算阻挡）。 */
export function isSegmentBlocked(map: BakedMap, ax: number, ay: number, bx: number, by: number): boolean {
  if (!isStandable(map, ax, ay) || !isStandable(map, bx, by)) return true;
  const minX = Math.min(ax, bx);
  const maxX = Math.max(ax, bx);
  const minY = Math.min(ay, by);
  const maxY = Math.max(ay, by);
  for (const b of map.blockers) {
    if (maxX < b.minX || minX > b.maxX || maxY < b.minY || minY > b.maxY) continue;
    if (b.edges.some((e) => segmentsTouch(ax, ay, bx, by, e))) return true;
  }
  return false;
}
