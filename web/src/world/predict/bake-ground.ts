// 烘焙产物的地表材质层 ground（P1-C20，数据格式见后端 1960ccc）：default 铺满，再依次盖 areas、paths。
// 只用于画面（选地表贴图），不参与任何判定。全是整数毫米。
import type { BakedGround, BakedGroundArea, BakedGroundPath, PointMm } from "./bake-types";

type Raw = Readonly<Record<string, unknown>>;

const fail = (what: string): never => {
  throw new Error(`bake.ground: ${what}`);
};

function obj(v: unknown, what: string): Raw {
  return typeof v === "object" && v !== null && !Array.isArray(v) ? (v as Raw) : fail(`${what} 不是对象`);
}

function str(v: unknown, what: string): string {
  return typeof v === "string" && v.length > 0 ? v : fail(`${what} 不是非空字符串`);
}

function points(v: unknown, min: number, what: string): readonly PointMm[] {
  if (!Array.isArray(v) || v.length < min) return fail(`${what} 至少 ${min} 个点`);
  return v.map((p, i) => {
    if (!Array.isArray(p) || p.length !== 2 || !p.every((n) => Number.isInteger(n))) return fail(`${what}[${i}] 不是整数点`);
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
  if (!Number.isInteger(widthMm) || (widthMm as number) <= 0) fail(`paths[${i}].width_mm 不是正整数`);
  return { material: str(o["material"], `paths[${i}].material`), pointsMm: points(o["points_mm"], 2, `paths[${i}].points_mm`), widthMm: widthMm as number };
}

export const DEFAULT_GROUND: BakedGround = { defaultMaterial: "grass", areas: [], paths: [] };

/** 没有 ground 键时整张图默认草地。 */
export function parseGround(raw: unknown): BakedGround {
  if (raw === undefined) return DEFAULT_GROUND;
  const o = obj(raw, "ground");
  const list = (key: string): readonly unknown[] => (o[key] === undefined ? [] : Array.isArray(o[key]) ? (o[key] as unknown[]) : fail(`${key} 不是列表`));
  return {
    defaultMaterial: o["default"] === undefined ? DEFAULT_GROUND.defaultMaterial : str(o["default"], "default"),
    areas: list("areas").map(parseArea),
    paths: list("paths").map(parsePath),
  };
}
