// 把预测器接到世界状态层：权威位置、纠正、移速与动作锁定都从状态层取。
import { LifeState } from "../../gen/shj/v1/world_combat_pb";
import { MoveLockReason } from "../../gen/shj/v1/world_pb";
import type { WorldStore } from "../../state/world";
import type { SelfStatus } from "../../state/world";
import type { Predictor } from "./types";

/** 面板属性里的移速 ID（只供面板显示；预测用 SelfStatus.effectiveMoveSpeedMmS）。 */
export const MOVE_SPEED_STAT = "MOVE_SPEED";

/**
 * 不在存活状态或服务端下发了移动锁定（施法前后摇、非存活、硬控，DEC-2026-120①）时，不预测移动。
 * 不看 self.casting 来加锁：施法是否锁移动由服务端用锁定原因告诉客户端；客户端自己按 CastStarted 判定会在
 * 施法结束事件晚到时停住预测、扣住转向与停步，造成整段 DRIFT 回拉（总指挥 2026-12-02）。
 * 唯一放行：锁只有 CASTING、而且正在施放的是自己的普攻。服务端收到移动意图先放掉进行中的普攻再判锁
 * （scene/feel.go moved → cast.Machine.Release，只收普攻），压住移动反而要等普攻打完才动（总指挥 2026-12-26）。
 */
export function isMoveLocked(self: SelfStatus): boolean {
  if (self.lifeState !== LifeState.ALIVE) return true;
  if (self.moveLocks.length === 0) return false;
  return !releasableByMove(self);
}

/** 服务端会因移动放掉的施法锁：只有 CASTING 一种原因，且当前施法是自己的普攻。 */
function releasableByMove(self: SelfStatus): boolean {
  const onlyCasting = self.moveLocks.every((r) => r === MoveLockReason.CASTING);
  const basic = self.basicAttackSkillId;
  return onlyCasting && basic !== "" && self.casting !== null && self.casting.skillId === basic;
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
    const { self } = store.get();
    if (!self) return;
    const t = now();
    predictor.setSpeed(self.effectiveMoveSpeedMmS);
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
