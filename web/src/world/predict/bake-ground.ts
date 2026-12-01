// 烘焙产物的地表材质层 ground（P1-C20，数据格式见后端 1960ccc）：default 铺满，再依次盖 areas、paths。
// 只用于画面（选地表贴图），不参与任何判定。全是整数毫米。
import type { BakedGround, BakedGroundArea, BakedGroundPath, PointMm } from "./bake-types";

type Raw = Readonly<Record<string, unknown>>;

const fail = (what: string): never => {
  throw new Error(`bake.ground: ${what}`);
};

function obj(v: unknown, what: string): Raw {
  return typeof v === "object" && v !== null && !Array.isArray(v) ? (v as Raw) : fail(`${what} is not an object`);
}

function str(v: unknown, what: string): string {
  return typeof v === "string" && v.length > 0 ? v : fail(`${what} is not a non-empty string`);
}

function points(v: unknown, min: number, what: string): readonly PointMm[] {
  if (!Array.isArray(v) || v.length < min) return fail(`${what} needs at least ${min} points`);
  return v.map((p, i) => {
    if (!Array.isArray(p) || p.length !== 2 || !p.every((n) => Number.isInteger(n))) return fail(`${what}[${i}] is not an integer point`);
    return [p[0] as number, p[1] as number] as const;
  });
}

function parseArea(raw: unknown, i: number): BakedGroundArea {
  const o = obj(raw, `areas[${i}]`);
  return { material: str(o["material"], `areas[${i}].material`), pointsMm: points(o["polygon_mm"], 3, `areas[${i}].polygon_mm`) };
}

function parsePath(raw: unknown, i: number): BakedGroundPath {
  const o = obj(raw, `paths[${i}]`);
  const widthMm = o["width_mm"];
  if (!Number.isInteger(widthMm) || (widthMm as number) <= 0) fail(`paths[${i}].width_mm is not a positive integer`);
  return { material: str(o["material"], `paths[${i}].material`), pointsMm: points(o["points_mm"], 2, `paths[${i}].points_mm`), widthMm: widthMm as number };
}

export const DEFAULT_GROUND: BakedGround = { defaultMaterial: "grass", areas: [], paths: [] };

/** 没有 ground 键时整张图默认草地。 */
export function parseGround(raw: unknown): BakedGround {
  if (raw === undefined) return DEFAULT_GROUND;
  const o = obj(raw, "ground");
  const list = (key: string): readonly unknown[] => (o[key] === undefined ? [] : Array.isArray(o[key]) ? (o[key] as unknown[]) : fail(`${key} is not a list`));
  return {
    defaultMaterial: o["default"] === undefined ? DEFAULT_GROUND.defaultMaterial : str(o["default"], "default"),
    areas: list("areas").map(parseArea),
    paths: list("paths").map(parsePath),
  };
}

/** 偶奇规则判断点在多边形内（边上的点算在内外都可以，只影响一像素的画面）。 */
function inPolygon(pts: readonly PointMm[], x: number, y: number): boolean {
  let inside = false;
  for (let i = 0, j = pts.length - 1; i < pts.length; j = i, i += 1) {
    const [xi, yi] = pts[i] as PointMm;
    const [xj, yj] = pts[j] as PointMm;
    if (yi > y !== yj > y && x < ((xj - xi) * (y - yi)) / (yj - yi) + xi) inside = !inside;
  }
  return inside;
}

/** 点到线段的距离平方。 */
function segmentDist2(x: number, y: number, a: PointMm, b: PointMm): number {
  const dx = b[0] - a[0];
  const dy = b[1] - a[1];
  const len2 = dx * dx + dy * dy;
  const t = len2 === 0 ? 0 : Math.max(0, Math.min(1, ((x - a[0]) * dx + (y - a[1]) * dy) / len2));
  const px = a[0] + t * dx - x;
  const py = a[1] + t * dy - y;
  return px * px + py * py;
}

function onPath(p: BakedGroundPath, x: number, y: number): boolean {
  const half2 = (p.widthMm / 2) ** 2;
  for (let i = 1; i < p.pointsMm.length; i += 1) {
    if (segmentDist2(x, y, p.pointsMm[i - 1] as PointMm, p.pointsMm[i] as PointMm) <= half2) return true;
  }
  return false;
}

/** 某点（整数毫米）的地表材质：default 铺满，再依次盖 areas、paths，后盖前。 */
export function materialAt(ground: BakedGround, xMm: number, yMm: number): string {
  for (let i = ground.paths.length - 1; i >= 0; i -= 1) {
    const p = ground.paths[i] as BakedGroundPath;
    if (onPath(p, xMm, yMm)) return p.material;
  }
  for (let i = ground.areas.length - 1; i >= 0; i -= 1) {
    const a = ground.areas[i] as BakedGroundArea;
    if (inPolygon(a.pointsMm, xMm, yMm)) return a.material;
  }
  return ground.defaultMaterial;
}

/** 给地面来源用：按米坐标查材质（地面按米分格画）。 */
export function materialAtMetres(ground: BakedGround): (xM: number, yM: number) => string {
  return (xM, yM) => materialAt(ground, Math.round(xM * 1000), Math.round(yM * 1000));
}
