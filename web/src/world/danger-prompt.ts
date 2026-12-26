// 预警与关键提示（UI-HUD-005）：自己站在敌方范围预警里，或被敌方单体技能锁定时，在屏幕中央提示“躲开”与倒计时。
// 只是提示：判定在服务端，范围与时长都取预警跟踪已经算好的那一份（telegraph-tracker、telegraph-geometry），不另算一套。
import { MonsterRank } from "../gen/shj/v1/world_pb";
import config from "./render-config.json";
import type { AimGeometry, Pt } from "./scene/aim-geometry";

/** 中央提示的前摇门槛（毫秒，render-config telegraph.promptMinWindupMs）。 */
export const DANGER_PROMPT_MIN_WINDUP_MS: number = config.telegraph.promptMinWindupMs;

const PROMINENT_RANKS: ReadonlySet<MonsterRank> = new Set([MonsterRank.ELITE, MonsterRank.CAVE_BOSS, MonsterRank.REGION_BOSS]);

/** 地面红圈的前摇门槛（毫秒，render-config telegraph.groundMinWindupMs，手感裁定⑧）。 */
export const GROUND_MIN_WINDUP_MS: number = config.telegraph.groundMinWindupMs;

const NORMAL_RANKS: ReadonlySet<MonsterRank> = new Set([MonsterRank.NORMAL_MELEE, MonsterRank.NORMAL_RANGED, MonsterRank.NORMAL_HEAVY]);

/**
 * 这次施法画不画地面预警（总指挥 2026-12-26 手感裁定⑧）：普通怪、前摇短于门槛的非重型技能不画（只在怪身上做出手闪）；
 * 精英、首领、稀有、重型与玩家的一律画。客户端显示层规则。
 */
export function drawsGroundTelegraph(w: PromptWorthiness & { readonly hostile: boolean }): boolean {
  if (!w.hostile || w.heavy || !NORMAL_RANKS.has(w.casterRank)) return true;
  return w.windupMs >= GROUND_MIN_WINDUP_MS;
}

export interface PromptWorthiness {
  /** 技能带重型标记（feel.hit_heavy / budget.heavy_burst）；服务端下发前一律为 false。 */
  readonly heavy: boolean;
  readonly windupMs: number;
  /** 施法者的怪物档位；玩家与未知为 UNSPECIFIED。 */
  readonly casterRank: MonsterRank;
}

/** 这次施法值不值得弹中央提示：重型、前摇达到门槛、或施法者是精英与首领，三者有一即可（总指挥 2026-12-25）。 */
export function promptWorthy(w: PromptWorthiness): boolean {
  return w.heavy || w.windupMs >= DANGER_PROMPT_MIN_WINDUP_MS || PROMINENT_RANKS.has(w.casterRank);
}

export interface DangerSource {
  readonly hostile: boolean;
  /** promptWorthy 的结果；不够重的只画地面预警，不进中央提示。 */
  readonly worthy: boolean;
  /** 预警在世界里的折线（米）；单体预警目标不在视野时为 null。 */
  readonly geometry: AimGeometry | null;
  /** 单体技能的目标；范围技能为 0。 */
  readonly targetId: bigint;
  readonly remainingMs: number;
}

export interface DangerPrompt {
  /** area：站在敌方范围预警里；targeted：被敌方单体技能锁定。 */
  readonly kind: "area" | "targeted";
  readonly remainingMs: number;
}

/** 射线法判断点在封闭折线内。 */
function inside(g: AimGeometry, p: Pt): boolean {
  if (!g.closed || g.points.length < 3) return false;
  let hit = false;
  const pts = g.points;
  for (let i = 0, j = pts.length - 1; i < pts.length; j = i++) {
    const a = pts[i];
    const b = pts[j];
    if (a === undefined || b === undefined) continue;
    if (a.y > p.y !== b.y > p.y && p.x < ((b.x - a.x) * (p.y - a.y)) / (b.y - a.y) + a.x) hit = !hit;
  }
  return hit;
}

function kindOf(s: DangerSource, selfId: bigint, self: Pt): DangerPrompt["kind"] | null {
  if (!s.hostile || !s.worthy) return null;
  if (s.targetId !== 0n) return s.targetId === selfId ? "targeted" : null;
  return s.geometry !== null && inside(s.geometry, self) ? "area" : null;
}

/** 当前该提示的危险：取最快落下的一个；没有返回 null。 */
export function dangerPromptOf(sources: readonly DangerSource[], selfId: bigint | null, self: Pt): DangerPrompt | null {
  if (selfId === null) return null;
  let best: DangerPrompt | null = null;
  for (const s of sources) {
    const kind = kindOf(s, selfId, self);
    if (kind !== null && (best === null || s.remainingMs < best.remainingMs)) best = { kind, remainingMs: s.remainingMs };
  }
  return best;
}
