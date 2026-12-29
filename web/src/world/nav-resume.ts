// 打完自动续走（总指挥 2026-12-29 裁定）：任务寻路途中被怪打、自动选中反击，追击接管移动后寻路报“被打断”；
// 这次追击是自动反击触发的（不是玩家点的），追击的目标死了或脱离、近处没有别的敌人在打自己，等一小会儿自动续走同一任务。
// 等待期间玩家按方向键、点地面或手动选目标，就不再续走。阈值在 input/combat-config.json 的 navResume。

import { LifeState } from "../gen/shj/v1/world_combat_pb";
import type { WorldState } from "../state/world";

export interface NavResumeConfig {
  /** 条件满足后等这么久再续走。 */
  readonly delayMs: number;
  /** 这个半径内有敌人打自己就不续走（判定由调用方按 recentHitMs 与 nearM 算 hitByNearHostile）。 */
  readonly nearM: number;
  readonly recentHitMs: number;
}

export interface NavResumeFacts {
  /** 还在追击（含走近再放）。 */
  readonly chasing: boolean;
  /** 选中的目标还活着、没有脱战回位。 */
  readonly targetEngaged: boolean;
  /** nearM 内有敌人在 recentHitMs 内打过自己。 */
  readonly hitByNearHostile: boolean;
}

export interface NavResume {
  /** 被打后自动选中打自己的怪并反击。 */
  autoEngaged(): void;
  /** 玩家自己移动（方向键、点地面）或手动选目标、点怪。 */
  manual(): void;
  /** 在途的寻路被追击接管而结束；questId 是当时在导航的任务，没有为 null。 */
  combatInterrupted(questId: string | null): void;
  /** 每帧调用；到了续走的时候返回任务 ID（只返回一次），否则 null。 */
  tick(nowMs: number, facts: NavResumeFacts): string | null;
  pending(): string | null;
}

export function createNavResume(config: NavResumeConfig): NavResume {
  let auto = false;
  let wait: { readonly questId: string; readySince: number | null } | null = null;
  return {
    autoEngaged() {
      auto = true;
    },
    manual() {
      auto = false;
      wait = null;
    },
    combatInterrupted(questId) {
      wait = auto && questId !== null ? { questId, readySince: null } : null;
    },
    tick(nowMs, facts) {
      if (wait === null) return null;
      if (facts.chasing || facts.targetEngaged || facts.hitByNearHostile) {
        wait.readySince = null;
        return null;
      }
      wait.readySince ??= nowMs;
      if (nowMs - wait.readySince < config.delayMs) return null;
      const { questId } = wait;
      wait = null;
      auto = false;
      return questId;
    },
    pending: () => wait?.questId ?? null,
  };
}

/** nearM 内有活着的敌人在 recentHitMs 内打过自己；posOf 对已死或不在视野的实体返回 null。 */
export function hitByNearHostile(
  attackers: ReadonlyMap<bigint, number>,
  nowMs: number,
  self: { readonly x: number; readonly y: number },
  posOf: (id: bigint) => { readonly x: number; readonly y: number } | null,
  config: NavResumeConfig,
): boolean {
  for (const [id, at] of attackers) {
    if (nowMs - at > config.recentHitMs) continue;
    const p = posOf(id);
    if (p !== null && Math.hypot(p.x - self.x, p.y - self.y) <= config.nearM) return true;
  }
  return false;
}

/** 从世界状态取这一帧的续走条件：追击中、目标还活着且没脱战回位、近处有敌人刚打过自己。 */
export function navResumeFacts(
  state: WorldState,
  combat: { readonly selected: bigint | null; readonly chasing: boolean },
  attackers: ReadonlyMap<bigint, number>,
  self: { readonly x: number; readonly y: number },
  nowMs: number,
  config: NavResumeConfig,
): NavResumeFacts {
  const target = combat.selected === null ? undefined : state.entities.get(combat.selected);
  const targetEngaged = target !== undefined && target.lifeState === LifeState.ALIVE && target.returning !== true;
  const posOf = (id: bigint): { x: number; y: number } | null => {
    const e = state.entities.get(id);
    return e === undefined || e.lifeState !== LifeState.ALIVE ? null : { x: e.position.xMm / 1000, y: e.position.yMm / 1000 };
  };
  return { chasing: combat.chasing, targetEngaged, hitByNearHostile: hitByNearHostile(attackers, nowMs, self, posOf, config) };
}
