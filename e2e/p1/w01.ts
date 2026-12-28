// W01 青丘外围的点位（米）。刷怪带与刷怪点从 data/maps/w01/map.yaml 读（map-data.ts，ISS-371c）；其余仍抄自 map.yaml，地图改了这里跟着改。
import { circle, circlesIn } from "./map-data";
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
/** 草谷普通刷怪带 sp_qh_a（青丘狐灵 m101、山魈 m102）的展示圈，spawn_groups.qingqiu_a_normal 的回巢半径 20 米。 */
const GRASS_BAND = circle("w01", "spawn_circles", "sp_qh_a");
export const GRASS: Pos = { x: GRASS_BAND.x, y: GRASS_BAND.y };
/** 草谷带的 18 个固定刷怪点（sp_qh_a_01…18），怪实际刷在这些点上。 */
const GRASS_POINTS = circlesIn("w01", "spawn_circles", "sp_qh_a_");
/** 开发刷新点 sp_qh_brute（试炼凶傀 m_dev_brute，半径 3 米，只在 dev/test 加载；第 14 步用）。 */
export const BRUTE = { x: 72, y: 12 } as const;
export const GRASS_RADIUS_M = GRASS_BAND.radius;
export const GRASS_RETURN_M = 20;
export const GRASS_MONSTERS = ["m101", "m102"] as const;
/** 站在草谷刷怪带靠营地一侧的边上：离营地最近的那个刷怪点，往营地方向退 2 米（展示圈只做展示，按真实刷怪点取）。 */
export const GRASS_EDGE: Pos = edgeToward(GRASS_POINTS, CAMP, 2);
/** 开发练功点 sp_qh_train（只在 dev/test 加载）。1e41ab8a 起挪出安全区边距（ISS-304），在营地正南。 */
export const TRAIN = { x: 28, y: 80 } as const;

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

/**
 * 营地外、离练功点和刷怪带都远的空地：断线重连在这里做，免得被怪打。P2-D18 起营地北栅从 (36,48) 到 (48,48) 是实体阻挡，
 * 原来的 (36,48) 压在栅线上（2026-12-17 第 12 步甲被拐进营地卡在木箱前），挪到北栅外 8 米、北口正北。
 * 离草谷刷怪带中心 48 米：怪约在 36 米处放弃追击，甲还要再走 12 米，第 12 步来得及看到它掉头。
 */
export const QUIET = { x: 30, y: 56 } as const;
/**
 * 第 12 步拉怪用：草谷刷怪带最北一排的两个固定刷怪点（map.yaml sp_qh_a_01、sp_qh_a_02），各配一个拉怪站位（点正南 13 米，
 * 离别的刷怪点都超过 8 米仇恨距离，两点离站位的距离差超过目标框距离匹配容差 2 米）。
 * 拉到的怪往 LEASH_ESCAPE 带：离两个点都超过 29 米（追击距离 20 米），一路离别的刷怪点 9 米以上、离试炼凶傀 12 米以上，
 * 离营地东栅 10 米，不进安全区。
 */
const NORTH_A = circle("w01", "spawn_circles", "sp_qh_a_01");
const NORTH_B = circle("w01", "spawn_circles", "sp_qh_a_02");
export const GRASS_NORTH_PULLS: readonly { readonly home: Pos; readonly from: Pos }[] = [
  { home: { x: NORTH_A.x, y: NORTH_A.y }, from: { x: NORTH_A.x - 1, y: NORTH_A.y - 13.179 } },
  { home: { x: NORTH_B.x, y: NORTH_B.y }, from: { x: NORTH_B.x + 1, y: NORTH_B.y - 13.179 } },
];
export const LEASH_ESCAPE = { x: 58, y: 12 } as const;
/** 营地安全区里、东口内侧（回满血用；D18 后营地只能从路口进出）。 */
export const CAMP_EAST_INSIDE = { x: 42, y: 35 } as const;
/** 离 QUIET 超过 44 米（留 4 米边）、路上没有阻挡与刷怪带的点（第 8 步乙走远）。 */
export const FAR_FROM_QUIET = { x: 30, y: 104 } as const;

export function inCircle(p: Pos, c: Pos, r: number): boolean {
  return Math.hypot(p.x - c.x, p.y - c.y) <= r;
}

/**
 * 营地木栅（P2-D18 起是实体阻挡，data/maps/w01/map.yaml 的 qh_fence_*）围成 x、y 都在 10–48 米的方框，
 * 四个路口各留一段缺口。营地里外直线走会撞木栅，改从最近的路口进出：每个路口给栅内、栅外各一个点。
 */
const CAMP_BOX = { x0: 10, y0: 10, x1: 48, y1: 48 } as const;
const CAMP_GAPS: readonly (readonly [Pos, Pos])[] = [
  [{ x: 31, y: 45 }, { x: 31, y: 51 }], // 北口 x 26–36
  [{ x: 31, y: 13 }, { x: 31, y: 7 }], // 南口 x 26–36
  [{ x: 13, y: 39 }, { x: 7, y: 39 }], // 西口 y 34–44
  [{ x: 45, y: 35 }, { x: 51, y: 35 }], // 东口 y 30–40
];

export function inCamp(p: Pos): boolean {
  return p.x > CAMP_BOX.x0 && p.x < CAMP_BOX.x1 && p.y > CAMP_BOX.y0 && p.y < CAMP_BOX.y1;
}

/** 从 from 走到 to 要先经过的路口点（同在营地里或同在营地外时为空）。 */
export function campWaypoints(from: Pos, to: Pos): Pos[] {
  const fromIn = inCamp(from);
  if (fromIn === inCamp(to)) return [];
  const d = (a: Pos, b: Pos): number => Math.hypot(a.x - b.x, a.y - b.y);
  let best: Pos[] = [];
  let bestLen = Infinity;
  for (const [inner, outer] of CAMP_GAPS) {
    const path = fromIn ? [inner, outer] : [outer, inner];
    const len = d(from, path[0] as Pos) + d(path[1] as Pos, to);
    if (len < bestLen) [best, bestLen] = [path, len];
  }
  return best;
}

/** points 里离 to 最近的点，朝 to 方向退 backM 米。 */
function edgeToward(points: readonly Pos[], to: Pos, backM: number): Pos {
  const near = points.reduce((a, b) => (Math.hypot(b.x - to.x, b.y - to.y) < Math.hypot(a.x - to.x, a.y - to.y) ? b : a));
  const d = Math.hypot(to.x - near.x, to.y - near.y);
  return { x: near.x + ((to.x - near.x) * backM) / d, y: near.y + ((to.y - near.y) * backM) / d };
}
