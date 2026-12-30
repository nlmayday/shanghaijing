// 控制状态（P2-A02 接线，UI-HUD-003 技能区“被控、沉默”与 UI-HUD-005 关键提示）：服务端把眩晕、沉默等放进实体的
// 状态列表（EffectState），客户端只按状态 ID 归类显示，不判断能不能放技能、能不能走（那由服务端决定）。
// 分类照 data/config/skill/status.yaml 的 category：HARD_CC、BEHAVIOR_LIMIT（沉默、缴械）、ROOT、KNOCKBACK。
import { StatusCategory, type EffectState } from "../gen/shj/v1/world_combat_pb";
import { CONTROL_KIND_BY_STATUS } from "../app/panels/hud/control-ids";
import type { HudControlKind } from "../app/panels/hud/hud-types";

export type ControlKind = HudControlKind;

/** 失控提示要显示的控制：最重的那个，剩余毫秒按服务端时刻算；不知道时为 null。 */
export interface ControlNow {
  readonly statusId: string;
  readonly kind: ControlKind;
  readonly remainingMs: number | null;
}

const KIND_BY_STATUS = CONTROL_KIND_BY_STATUS;

/** 轻重顺序：硬控什么都做不了，沉默不能放技能，缴械不能普攻，定身不能走，击退只是被推开。 */
export const CONTROL_SEVERITY: readonly ControlKind[] = ["hard", "silence", "disarm", "root", "knockback"];

export function controlKindOf(statusId: string): ControlKind | null {
  return KIND_BY_STATUS.get(statusId) ?? null;
}

/** 状态在轻重顺序里的位置；不是控制为 -1。 */
export function controlRankOf(statusId: string): number {
  const kind = controlKindOf(statusId);
  return kind === null ? -1 : CONTROL_SEVERITY.indexOf(kind);
}

const expiryOf = (e: EffectState): number => Number(e.expiresAtUnixMs);

/** 身上是否有未到期的霸体（状态分类 SUPER_ARMOR，E01 裁定⑤）；到期时刻为 0 表示没有到期时间。 */
export function hasSuperArmor(effects: readonly EffectState[], serverNowMs: number | null): boolean {
  return effects.some((e) => e.category === StatusCategory.SUPER_ARMOR && (serverNowMs === null || expiryOf(e) === 0 || expiryOf(e) > serverNowMs));
}

/** 身上最重的控制；同一状态多份取最晚到期。已到期的不算（服务端撤掉前的一两帧）。 */
export function controlOf(effects: readonly EffectState[], serverNowMs: number | null): ControlNow | null {
  let best: { e: EffectState; rank: number } | null = null;
  for (const e of effects) {
    const rank = controlRankOf(e.statusId);
    if (rank < 0) continue;
    if (serverNowMs !== null && expiryOf(e) > 0 && expiryOf(e) <= serverNowMs) continue;
    const better = best === null || rank < best.rank || (rank === best.rank && e.statusId === best.e.statusId && expiryOf(e) > expiryOf(best.e));
    if (better) best = { e, rank };
  }
  if (best === null) return null;
  const kind = CONTROL_SEVERITY[best.rank] as ControlKind;
  const at = expiryOf(best.e);
  return { statusId: best.e.statusId, kind, remainingMs: serverNowMs === null || at === 0 ? null : at - serverNowMs };
}

export interface ControlLinger {
  /** 每帧喂入这一刻的控制，返回该显示的：刚撤掉但出现还不满 minShowMs 时保留最后一个（剩余记 0）。 */
  step(next: ControlNow | null, nowMs: number): ControlNow | null;
}

/** 控制提示最短显示（hud-config controlMinShowMs，总指挥 2026-12-31）：600 毫秒的眩晕扣掉网络延迟后一闪而过看不清。只影响提示，不影响能不能行动。 */
export function createControlLinger(minShowMs: number): ControlLinger {
  let last: ControlNow | null = null;
  let shownAtMs = 0;
  return {
    step(next, nowMs) {
      if (next !== null) {
        if (last === null || last.statusId !== next.statusId) shownAtMs = nowMs;
        last = next;
        return next;
      }
      if (last === null || nowMs - shownAtMs >= minShowMs) {
        last = null;
        return null;
      }
      return { ...last, remainingMs: last.remainingMs === null ? null : 0 };
    },
  };
}
