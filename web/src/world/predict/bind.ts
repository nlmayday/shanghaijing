// 把预测器接到世界状态层：权威位置、纠正、移速与动作锁定都从状态层取。
import { LifeState } from "../../gen/shj/v1/world_combat_pb";
import type { WorldStore } from "../../state/world";
import type { SelfStatus } from "../../state/world";
import type { Predictor } from "./types";

/** 自身属性里的移速（毫米/秒，有效值）。 */
export const MOVE_SPEED_STAT = "MOVE_SPEED";

/** 前摇、后摇等施法期间、不在存活状态或服务端下发了移动锁定（硬控等，DEC-2026-120①）时，不预测移动。 */
export function isMoveLocked(self: SelfStatus): boolean {
  return self.casting !== null || self.lifeState !== LifeState.ALIVE || self.moveLocks.length > 0;
}

/**
 * 订阅状态层，返回取消订阅函数。
 * 新快照、复活（自身权威位置换了对象但没有纠正记录）→ 重置预测；新的位置纠正 → 对账。
 */
export function bindPredictor(store: WorldStore, predictor: Predictor, now: () => number): () => void {
  let seenPosition: SelfStatus["position"] | null = null;
  let seenCorrection: SelfStatus["lastCorrection"] = null;
  let seenEntity: bigint | null = null;

  const sync = (): void => {
    const { self, tickHz } = store.get();
    if (!self) return;
    const t = now();
    predictor.setTickHz(tickHz);
    predictor.setSpeed(self.stats.get(MOVE_SPEED_STAT) ?? 0);
    const fresh = self.lastCorrection !== null && self.lastCorrection !== seenCorrection;
    if (fresh && self.lastCorrection && seenEntity === self.entityId) {
      const { position, facingMdeg, reason, lastAcceptedSeq, tick } = self.lastCorrection;
      predictor.onCorrection({ position, facingMdeg, reason, lastAcceptedSeq, tick }, t);
    } else if (self.position !== seenPosition || seenEntity !== self.entityId) {
      predictor.reset(self.position, self.facingMdeg);
    }
    seenPosition = self.position;
    seenCorrection = self.lastCorrection;
    seenEntity = self.entityId;
    predictor.setLocked(isMoveLocked(self), t);
  };

  sync();
  return store.subscribe(sync);
}
