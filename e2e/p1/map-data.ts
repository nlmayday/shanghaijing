// 从 data/maps/<地图>/map.yaml 读点位（米），e2e 不再抄坐标：地图改了测试跟着走（ISS-371c，总指挥 2026-12-28）。
// map.yaml 的点位一律是一行一条的流式写法 `- {id: …, x_m: …, y_m: …, radius_m: …}`，这里按行取，不引 YAML 依赖。
import { readFileSync } from "node:fs";
import { dirname, resolve } from "node:path";
import { fileURLToPath } from "node:url";

export interface MapCircle {
  readonly id: string;
  readonly x: number;
  readonly y: number;
  readonly radius: number;
}

const ROOT = resolve(dirname(fileURLToPath(import.meta.url)), "..", "..");
const cache = new Map<string, readonly string[]>();

function lines(mapId: string): readonly string[] {
  const hit = cache.get(mapId);
  if (hit !== undefined) return hit;
  const text = readFileSync(resolve(ROOT, "data", "maps", mapId, "map.yaml"), "utf8").split("\n");
  cache.set(mapId, text);
  return text;
}

const num = (line: string, key: string): number | null => {
  const m = new RegExp(`\\b${key}:\\s*(-?[0-9.]+)`, "u").exec(line);
  return m === null ? null : Number(m[1]);
};

/** 某一节（如 spawn_circles、safe_zones）里 id 以 prefix 开头的圆形点位，按文件顺序。 */
export function circlesIn(mapId: string, section: string, prefix: string): readonly MapCircle[] {
  const out: MapCircle[] = [];
  let inside = false;
  for (const line of lines(mapId)) {
    if (/^[a-z_]+:/u.test(line)) inside = line.startsWith(`${section}:`);
    if (!inside) continue;
    const id = /\bid:\s*([A-Za-z0-9_]+)/u.exec(line)?.[1];
    const x = num(line, "x_m");
    const y = num(line, "y_m");
    if (id === undefined || !id.startsWith(prefix) || x === null || y === null) continue;
    out.push({ id, x, y, radius: num(line, "radius_m") ?? 0 });
  }
  return out;
}

/** 按 id 取一个点位；找不到直接抛错（地图改名时测试立刻失败，而不是走到错误的地方）。 */
export function circle(mapId: string, section: string, id: string): MapCircle {
  const hit = circlesIn(mapId, section, id).find((c) => c.id === id);
  if (hit === undefined) throw new Error(`${mapId} map.yaml ${section} 里没有 ${id}`);
  return hit;
}
