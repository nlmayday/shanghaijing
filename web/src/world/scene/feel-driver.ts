// 打击感驱动（P1 v0.1）：把表现提示里的命中与出招事实交给实体显示，并维护顿帧时钟与震屏。
// 顿帧只改“表现时间”（实体动作与他人插值显示用它），状态层、预测、网络与伤害数字都照常按真实时间走。
import type { CueOutput } from "../fx/cues";
import { createHitstopClock, hitFeel, shakeOffset, type ShakeSpec } from "../fx/hit-feel";
import type { WorldEntities } from "./world-entities";

interface SelfSource {
  get(): { readonly self: { readonly entityId: bigint } | null };
}

export interface FeelDriver {
  apply(out: CueOutput, nowMs: number): void;
  /** 真实时间 → 表现时间（顿帧时停住，之后追回）。 */
  present(nowMs: number): number;
  /** 此刻的震屏偏移（窗口像素）。 */
  shake(nowMs: number): { dx: number; dy: number };
  /** 镜头抖动开关（设置 camera_shake，UI-SET-003）；关掉时不震屏，顿帧与受击反馈照常。 */
  setShakeEnabled(on: boolean): void;
}

const STILL = { dx: 0, dy: 0 };

export function createFeelDriver(store: SelfSource, entities: Pick<WorldEntities, "hit" | "cast">): FeelDriver {
  const clock = createHitstopClock();
  let lastPresent = 0;
  let shaking: { readonly bornMs: number; readonly spec: ShakeSpec } | null = null;
  let shakeOn = true;
  return {
    apply(out, nowMs) {
      for (const fact of out.casts) entities.cast(fact, lastPresent);
      const selfId = store.get().self?.entityId ?? null;
      for (const h of out.hits) {
        const mine = selfId !== null && (h.sourceId === selfId || h.targetId === selfId);
        const feel = hitFeel(h.strength, h.critical, mine);
        entities.hit(h.targetId, h.strength, lastPresent, { sourceId: h.sourceId, feel });
        clock.freeze(nowMs, feel.hitstopMs);
        if (shakeOn && feel.shakePx > 0) shaking = { bornMs: nowMs, spec: feel.shake };
      }
    },
    present(nowMs) {
      lastPresent = clock.at(nowMs);
      return lastPresent;
    },
    setShakeEnabled(on) {
      shakeOn = on;
      if (!on) shaking = null;
    },
    shake(nowMs) {
      if (shaking === null) return STILL;
      const s = shakeOffset(nowMs - shaking.bornMs, shaking.spec);
      if (s === null) shaking = null;
      return s ?? STILL;
    },
  };
}
