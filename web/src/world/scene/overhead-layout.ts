// 头顶布局（纯函数）：名字与血条的位置，以及伤害数字的起点与连续数字的错开。
// 数字从名字顶部之上起跳；同一目标短时间内的多个数字按序号横向交替、纵向逐级抬高，不压名字与血条。
import { MonsterRank } from "../../gen/shj/v1/world_pb";
import { worldToScreen } from "../projection";
import config from "../render-config.json";

const cfg = config.damageNumbers;
/** 身体顶部（1.75 米）在脚底之上的像素。 */
export const BODY_HEIGHT_PX = -worldToScreen({ x: 0, y: 0, z: 1.75 }).sy;
/** 血条顶边相对脚底的 y（负为向上）。 */
export const HP_BAR_TOP_Y = -BODY_HEIGHT_PX - config.overheadGapPx - config.hpBarHeightPx;
/** 名字文字底边相对脚底的 y。 */
export const NAME_BOTTOM_Y = HP_BAR_TOP_Y - config.overheadGapPx;

/** 名字顶部相对脚底的 y（负为向上）。 */
export function overheadTopPx(): number {
  return NAME_BOTTOM_Y - config.labelFontPx;
}

/**
 * 数字底边的 y：脚底 y 加上名字顶部，再抬高一个间隙。身体高度是世界像素；身体之上的名字、血条与间隙是屏幕像素，
 * 乘界面系数 uiScale 换回世界像素（P1 v0.1：头顶内容屏幕大小固定）。bodyPx 是目标实际的身高像素（名字条放在实际精灵
 * 头顶之上，精灵比 1.75 米高时数字也要跟着抬高，P1-C19 验收意见），不给时按 1.75 米。
 */
export function floaterOriginY(footSy: number, uiScale = 1, bodyPx = BODY_HEIGHT_PX): number {
  const aboveBody = -BODY_HEIGHT_PX - overheadTopPx() + cfg.aboveOverheadGapPx;
  return footSy - bodyPx - aboveBody * uiScale;
}

/** 界面系数：世界容器缩放的倒数（夹在配置范围内），头顶名字、血条、伤害数字乘它，屏幕上大小固定。 */
export function uiScaleFor(worldScale: number): number {
  if (!(worldScale > 0)) return 1;
  return Math.min(config.uiScaleMax, Math.max(config.uiScaleMin, 1 / worldScale));
}

/**
 * 名牌避让的优先级（越小越留在原位）。总指挥 2026-12-29（P1-C19 后续）：自己永远固定在头顶、不参与避让（0），
 * 选中目标第二（1），其余单位照旧错开（2）。近战贴身打怪时自己的名牌不上下跳，挪的是目标的名牌。
 */
export function platePriority(id: bigint, selfId: bigint, selectedId: bigint | null): number {
  if (id === selfId) return 0;
  return id === selectedId ? 1 : 2;
}

export interface PlateAnchor {
  readonly id: bigint;
  /** 名字条中心的 x 与底边的 y（世界像素，y 向下）。 */
  readonly x: number;
  readonly y: number;
  /** 越小越优先留在原位（自己 0、选中目标 1、其他 2，见 platePriority）。 */
  readonly priority: number;
  /** 名字实际宽度（屏幕像素，未乘界面系数）；比默认框宽时按它判断重叠（带词缀的名字更长）。 */
  readonly widthPx?: number;
}

/**
 * 头顶名字条错开：按优先级依次放，与已放好的框重叠就往上抬一个名字条高，直到不重叠（最多 plateMaxLift 级）。
 * 名字条按屏幕像素固定大小，世界像素里的尺寸乘界面系数 uiScale。返回每条的纵向偏移（世界像素，负为向上）。
 */
export function staggerPlates(plates: readonly PlateAnchor[], uiScale: number): ReadonlyMap<bigint, number> {
  const widthOf = (p: PlateAnchor): number => Math.max(config.plateWidthPx, p.widthPx ?? 0) * uiScale;
  const h = config.plateHeightPx * uiScale;
  const placed: { left: number; right: number; top: number; bottom: number }[] = [];
  const out = new Map<bigint, number>();
  const hits = (left: number, right: number, top: number, bottom: number): boolean =>
    placed.some((p) => left < p.right && right > p.left && top < p.bottom && bottom > p.top);
  for (const p of [...plates].sort((a, b) => a.priority - b.priority)) {
    const w = widthOf(p);
    const [left, right] = [p.x - w / 2, p.x + w / 2];
    let lift = 0;
    while (lift < config.plateMaxLift && hits(left, right, p.y - h - lift * h, p.y - lift * h)) lift += 1;
    const dy = hits(left, right, p.y - h - lift * h, p.y - lift * h) ? 0 : -lift * h;
    placed.push({ left, right, top: p.y + dy - h, bottom: p.y + dy });
    out.set(p.id, dy === 0 ? 0 : dy);
  }
  return out;
}

export interface StackOffset {
  readonly dx: number;
  readonly dy: number;
}

/** 第 seq 个数字相对起点的偏移：纵向逐个抬高；横向按 0、+1、-1、+2、-2… 个步长交替，在 stackColumns 列内循环。 */
export function floaterOffset(seq: number): StackOffset {
  if (seq <= 0) return { dx: 0, dy: 0 };
  const col = seq % cfg.stackColumns;
  const step = Math.ceil(col / 2);
  const side = col % 2 === 1 ? 1 : -1;
  return { dx: side * step * cfg.stackStepXPx, dy: -seq * cfg.stackStepYPx };
}

export interface StackTracker {
  /** 取目标的下一个序号；距该目标上一个数字超过窗口则从 0 重新开始。 */
  next(targetId: bigint, nowMs: number): number;
}

export function createStackTracker(windowMs: number): StackTracker {
  const last = new Map<bigint, { seq: number; atMs: number }>();
  return {
    next(targetId, nowMs) {
      const prev = last.get(targetId);
      const seq = prev && nowMs - prev.atMs <= windowMs ? prev.seq + 1 : 0;
      last.set(targetId, { seq, atMs: nowMs });
      if (last.size > cfg.maxActive) for (const [id, v] of last) if (nowMs - v.atMs > windowMs) last.delete(id);
      return seq;
    },
  };
}

/**
 * 名字条簇的抬高量：每条名字条之上，所在簇（错开后横向重叠、纵向相接或相隔不到 plateClusterGapPx 的一叠）比它自己的顶边再高出多少（世界像素，不小于 0）。
 * 单独一条为 0。伤害数字起点按它再抬高，不压簇里任何一块名字条。out 可传入复用的 Map（热路径不分配）。
 */
export function plateClusterRaise(
  plates: readonly PlateAnchor[],
  lifts: ReadonlyMap<bigint, number>,
  uiScale: number,
  out: Map<bigint, number> = new Map(),
): Map<bigint, number> {
  out.clear();
  const n = plates.length;
  const w = config.plateWidthPx * uiScale;
  const h = config.plateHeightPx * uiScale;
  const eps = h * 1e-6;
  const maxTopDiff = h + config.plateClusterGapPx * uiScale;
  const group = scratchGroup;
  const top = scratchTop;
  group.length = n;
  top.length = n;
  for (let i = 0; i < n; i += 1) {
    const p = plates[i] as PlateAnchor;
    group[i] = i;
    top[i] = p.y + (lifts.get(p.id) ?? 0) - h;
  }
  const find = (i: number): number => {
    let r = i;
    while (group[r] !== r) r = group[r] as number;
    return r;
  };
  for (let i = 0; i < n; i += 1) {
    const a = plates[i] as PlateAnchor;
    for (let j = i + 1; j < n; j += 1) {
      const b = plates[j] as PlateAnchor;
      const touchX = Math.abs(a.x - b.x) < w - eps;
      const touchY = Math.abs((top[i] as number) - (top[j] as number)) <= maxTopDiff + eps;
      if (touchX && touchY) group[find(i)] = find(j);
    }
  }
  const clusterTop = scratchClusterTop;
  clusterTop.length = n;
  clusterTop.fill(Infinity);
  for (let i = 0; i < n; i += 1) {
    const r = find(i);
    clusterTop[r] = Math.min(clusterTop[r] as number, top[i] as number);
  }
  for (let i = 0; i < n; i += 1) out.set((plates[i] as PlateAnchor).id, (top[i] as number) - (clusterTop[find(i)] as number));
  return out;
}

// 每帧复用的临时数组（世界循环热路径不分配）。
const scratchGroup: number[] = [];
const scratchTop: number[] = [];
const scratchClusterTop: number[] = [];

const BOSS_RANKS: ReadonlySet<MonsterRank> = new Set([MonsterRank.CAVE_BOSS, MonsterRank.REGION_BOSS, MonsterRank.TEAM_BOSS]);

/** 首领类单位名牌在头顶之上额外抬高的像素（世界像素）：显示高度乘 bossPlate.raiseMul；其他单位为 0。 */
export function bossPlateRaisePx(rank: MonsterRank | undefined, heightPx: number): number {
  if (rank === undefined || !BOSS_RANKS.has(rank) || !(heightPx > 0)) return 0;
  return heightPx * config.bossPlate.raiseMul;
}
