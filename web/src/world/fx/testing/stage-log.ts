// 测试用舞台：只记录绘制调用的参数。
import type { FxEffectSpec, FxFlashSpec, FxProjectileSpec, FxStage, FxTelegraphSpec } from "../stage";

export interface FxSpecLog {
  readonly telegraph: FxTelegraphSpec[];
  readonly flash: FxFlashSpec[];
  readonly projectile: FxProjectileSpec[];
  /** 程序化特效；没给数组时不记录。 */
  readonly effect?: FxEffectSpec[];
}

export function recordingStage(log: FxSpecLog): FxStage {
  return {
    telegraph: (s) => void log.telegraph.push(s),
    flash: (s) => void log.flash.push(s),
    projectile: (s) => void log.projectile.push(s),
    effect: (s) => void log.effect?.push(s),
  };
}
