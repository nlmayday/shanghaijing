// W01 青丘外围的点位（米），抄自 data/maps/w01/map.yaml；地图改了这里跟着改。
import type { Pos } from "./world";

/** 营地安全区 safe_qh：圆心与半径。 */
export const CAMP = { x: 28, y: 28 } as const;
export const CAMP_RADIUS_M = 18;
/** 出生点 spawn_qh 与半径。 */
export const SPAWN = { x: 24, y: 25 } as const;
export const SPAWN_RADIUS_M = 2;
/** 复活点 respawn_qh（青丘驿）与半径。 */
export const RESPAWN = { x: 31, y: 27 } as const;
export const RESPAWN_RADIUS_M = 2;
/** 草谷普通刷怪带 sp_qh_a（青丘狐灵 m101、山魈 m102），spawn_groups.qingqiu_a_normal 的回巢半径 20 米。 */
export const GRASS = { x: 78, y: 60 } as const;
/** 开发刷新点 sp_qh_brute（试炼凶傀 m_dev_brute，半径 3 米，只在 dev/test 加载；第 14 步用）。 */
export const BRUTE = { x: 72, y: 12 } as const;
export const GRASS_RADIUS_M = 16;
export const GRASS_RETURN_M = 20;
export const GRASS_MONSTERS = ["m101", "m102"] as const;
/** 站在草谷刷怪带靠营地一侧的边上。 */
export const GRASS_EDGE = { x: 68, y: 50 } as const;
/** 开发练功点 sp_qh_train（只在 dev/test 加载）。1e41ab8a 起挪出安全区边距（ISS-304），在营地正南。 */
export const TRAIN = { x: 28, y: 68 } as const;

/** 西崖阻挡 blk_qh_1 的东边：从 (18,62) 到 (20,100)。 */
const CLIFF_EAST = [
  { x: 18, y: 62 },
  { x: 20, y: 100 },
] as const;
/** 西崖东侧可走的一点，和向西推进时的目标点（在阻挡里面）。 */
export const CLIFF_APPROACH = { x: 25, y: 80 } as const;
export const CLIFF_INSIDE = { x: 10, y: 80 } as const;

/** 西崖东边在纵坐标 y 处的横坐标。 */
export function cliffEdgeX(y: number): number {
  const [a, b] = CLIFF_EAST;
  return a.x + ((y - a.y) * (b.x - a.x)) / (b.y - a.y);
}

/** 营地外、离练功点和刷怪带都远的空地：断线重连在这里做，免得被怪打。 */
export const QUIET = { x: 36, y: 48 } as const;
/** 离 QUIET 超过 44 米、路上没有阻挡与刷怪带的点（第 8 步乙走远）。 */
export const FAR_FROM_QUIET = { x: 36, y: 100 } as const;

export function inCircle(p: Pos, c: Pos, r: number): boolean {
  return Math.hypot(p.x - c.x, p.y - c.y) <= r;
}
