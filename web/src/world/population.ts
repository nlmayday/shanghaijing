// 原型页上用来看帧率的静止单位：确定性地撒在出生点附近与各刷怪区内的可走位置。只是画面测试，不是刷怪规则。
import type { WhiteboxMap } from "./map";
import type { NavGrid } from "./movement/navgrid";

export interface PlacedUnit {
  readonly id: string;
  readonly x: number;
  readonly y: number;
  /** 用哪一种占位精灵（下标，调用方取模）。 */
  readonly variant: number;
}

/** 出生点附近放的单位数，保证一进页面就能看到。 */
const NEAR_SPAWN = 8;
const NEAR_RADIUS_M = 12;
const MAX_TRIES = 50;

function lcg(seed: number): () => number {
  let s = seed >>> 0 || 1;
  return () => {
    s = (Math.imul(s, 1664525) + 1013904223) >>> 0;
    return s / 0x100000000;
  };
}

export function scatterUnits(map: WhiteboxMap, nav: NavGrid, count: number, seed: number): PlacedUnit[] {
  const rand = lcg(seed);
  const areas = [{ x: map.spawn.x, y: map.spawn.y, r: NEAR_RADIUS_M }, ...map.zones.filter((z) => z.kind !== "safe")];
  const out: PlacedUnit[] = [];
  for (let i = 0; i < count; i += 1) {
    const area = i < NEAR_SPAWN ? areas[0] : areas[1 + (i % Math.max(1, areas.length - 1))] ?? areas[0];
    if (!area) break;
    for (let t = 0; t < MAX_TRIES; t += 1) {
      const a = rand() * Math.PI * 2;
      const d = Math.sqrt(rand()) * area.r;
      const x = area.x + Math.cos(a) * d;
      const y = area.y + Math.sin(a) * d;
      if (nav.walkable(x, y)) {
        out.push({ id: `unit-${String(i).padStart(4, "0")}`, x, y, variant: Math.floor(rand() * 1000) });
        break;
      }
    }
  }
  return out;
}
