// 白盒地图（本地假数据）的格式与校验。一律以米为单位，坐标照 world-projection.md §1。
// 图层划分参照 03_content/10 §2：地表、阻挡、玩法区域、刷新、内容/地标。

export type ZoneKind = "safe" | "spawn" | "elite" | "boss" | "extract" | "portal";

export interface Polygon {
  readonly id: string;
  readonly polygon: readonly (readonly [number, number])[];
}

export interface Zone {
  readonly id: string;
  readonly kind: ZoneKind;
  readonly x: number;
  readonly y: number;
  readonly r: number;
  /** 场景镜头系数：进入该场地时镜头拉远到这个系数（world-projection.md §2）。 */
  readonly cameraZoom?: number;
}

/** 区域形状：圆或多边形，单位米。 */
export type Shape =
  | { readonly kind: "circle"; readonly x: number; readonly y: number; readonly r: number }
  | { readonly kind: "polygon"; readonly points: readonly (readonly [number, number])[] };

/** 烘焙产物里的镜头区：进入其形状时镜头系数切到 zoom。 */
export interface CameraZone {
  readonly id: string;
  readonly zoom: number;
  readonly shape: Shape;
}

/** 画调试色用的多边形区域（安全区等；圆形的放在 zones 里）。 */
export interface ZonePolygon {
  readonly id: string;
  readonly kind: ZoneKind;
  readonly polygon: readonly (readonly [number, number])[];
}

export interface Landmark {
  readonly id: string;
  readonly x: number;
  readonly y: number;
  /** 画面用高度（米），只影响白盒立柱的长短。 */
  readonly heightM: number;
}

export interface WhiteboxMap {
  readonly id: string;
  readonly unit: "m";
  readonly bounds: { readonly width: number; readonly height: number };
  /** 地图默认的场景镜头系数，没写为 1。 */
  readonly cameraZoom: number;
  readonly spawn: { readonly x: number; readonly y: number };
  readonly blockers: readonly Polygon[];
  readonly zones: readonly Zone[];
  /** 烘焙产物的镜头区；白盒假数据没有（用 zones 的 cameraZoom）。 */
  readonly cameraZones: readonly CameraZone[];
  readonly zonePolygons: readonly ZonePolygon[];
  readonly landmarks: readonly Landmark[];
  /** 地点圈（P2-C14）：烘焙标记里启用的精英点、妖王场地、区域出口；白盒假数据没有。 */
  readonly sites?: readonly Site[];
}

/** 地面上常显的地点圈（米）：精英点、妖王场地、区域出口。 */
export interface Site {
  readonly id: string;
  readonly kind: "elite" | "boss" | "portal";
  readonly x: number;
  readonly y: number;
  readonly r: number;
}

/** 场景镜头系数下限（world-projection.md §2）。 */
export const MIN_CAMERA_ZOOM = 0.6;

function zoomOf(v: unknown, what: string): number | undefined {
  if (v === undefined) return undefined;
  const z = num(v, what);
  if (z < MIN_CAMERA_ZOOM) throw new Error(`${what} must be at least ${MIN_CAMERA_ZOOM}`);
  return z;
}

const ZONE_KINDS: readonly ZoneKind[] = ["safe", "spawn", "elite", "boss", "extract", "portal"];

type Raw = Record<string, unknown>;

function obj(v: unknown, what: string): Raw {
  if (typeof v !== "object" || v === null || Array.isArray(v)) throw new Error(`${what} is not an object`);
  return v as Raw;
}

function num(v: unknown, what: string): number {
  if (typeof v !== "number" || !Number.isFinite(v)) throw new Error(`${what} is not a number`);
  return v;
}

function str(v: unknown, what: string): string {
  if (typeof v !== "string" || v === "") throw new Error(`${what} is not a string`);
  return v;
}

function list(v: unknown, what: string): unknown[] {
  if (!Array.isArray(v)) throw new Error(`${what} is not a list`);
  return v;
}

/** 射线法判断点是否在多边形内。 */
export function pointInPolygon(x: number, y: number, poly: readonly (readonly [number, number])[]): boolean {
  let inside = false;
  for (let i = 0, j = poly.length - 1; i < poly.length; j = i, i += 1) {
    const [xi, yi] = poly[i] ?? [0, 0];
    const [xj, yj] = poly[j] ?? [0, 0];
    if (yi > y !== yj > y && x < ((xj - xi) * (y - yi)) / (yj - yi) + xi) inside = !inside;
  }
  return inside;
}

function parseBlocker(raw: unknown, i: number, inBounds: (x: number, y: number) => boolean): Polygon {
  const b = obj(raw, `blockers[${i}]`);
  const pts = list(b["polygon"], `blockers[${i}].polygon`).map((p, k) => {
    const pair = list(p, `blockers[${i}].polygon[${k}]`);
    const x = num(pair[0], "x");
    const y = num(pair[1], "y");
    if (!inBounds(x, y)) throw new Error(`blockers[${i}] point outside bounds`);
    return [x, y] as const;
  });
  if (pts.length < 3) throw new Error(`blockers[${i}].polygon needs at least 3 points`);
  return { id: str(b["id"], `blockers[${i}].id`), polygon: pts };
}

function parseZone(raw: unknown, i: number, inBounds: (x: number, y: number) => boolean): Zone {
  const z = obj(raw, `zones[${i}]`);
  const kind = str(z["kind"], `zones[${i}].kind`) as ZoneKind;
  if (!ZONE_KINDS.includes(kind)) throw new Error(`zones[${i}].kind unknown: ${kind}`);
  const x = num(z["x"], `zones[${i}].x`);
  const y = num(z["y"], `zones[${i}].y`);
  const r = num(z["r"], `zones[${i}].r`);
  if (r <= 0) throw new Error(`zones[${i}].r must be positive`);
  if (!inBounds(x, y)) throw new Error(`zones[${i}] centre outside bounds`);
  const cameraZoom = zoomOf(z["cameraZoom"], `zones[${i}].cameraZoom`);
  const zone = { id: str(z["id"], `zones[${i}].id`), kind, x, y, r };
  return cameraZoom === undefined ? zone : { ...zone, cameraZoom };
}

function parseLandmark(raw: unknown, i: number, inBounds: (x: number, y: number) => boolean): Landmark {
  const l = obj(raw, `landmarks[${i}]`);
  const x = num(l["x"], `landmarks[${i}].x`);
  const y = num(l["y"], `landmarks[${i}].y`);
  if (!inBounds(x, y)) throw new Error(`landmarks[${i}] outside bounds`);
  return { id: str(l["id"], `landmarks[${i}].id`), x, y, heightM: num(l["heightM"], `landmarks[${i}].heightM`) };
}

export function parseWhiteboxMap(input: unknown): WhiteboxMap {
  const raw = obj(input, "map");
  if (raw["unit"] !== "m") throw new Error("map unit must be m");
  const b = obj(raw["bounds"], "bounds");
  const width = num(b["width"], "bounds.width");
  const height = num(b["height"], "bounds.height");
  if (width <= 0 || height <= 0) throw new Error("bounds must be positive");
  const inBounds = (x: number, y: number): boolean => x >= 0 && y >= 0 && x <= width && y <= height;
  const blockers = list(raw["blockers"], "blockers").map((v, i) => parseBlocker(v, i, inBounds));
  const s = obj(raw["spawn"], "spawn");
  const spawn = { x: num(s["x"], "spawn.x"), y: num(s["y"], "spawn.y") };
  if (!inBounds(spawn.x, spawn.y)) throw new Error("spawn outside bounds");
  if (blockers.some((bl) => pointInPolygon(spawn.x, spawn.y, bl.polygon))) throw new Error("spawn inside a blocker");
  return {
    id: str(raw["id"], "id"),
    unit: "m",
    bounds: { width, height },
    cameraZoom: zoomOf(raw["cameraZoom"], "cameraZoom") ?? 1,
    spawn,
    blockers,
    zones: list(raw["zones"], "zones").map((v, i) => parseZone(v, i, inBounds)),
    cameraZones: [],
    zonePolygons: [],
    landmarks: list(raw["landmarks"], "landmarks").map((v, i) => parseLandmark(v, i, inBounds)),
  };
}
