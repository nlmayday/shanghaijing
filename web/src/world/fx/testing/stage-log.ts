// 测试用舞台：只记录三个绘制调用的参数。
import type { FxFlashSpec, FxProjectileSpec, FxStage, FxTelegraphSpec } from "../stage";

export interface FxSpecLog {
  readonly telegraph: FxTelegraphSpec[];
  readonly flash: FxFlashSpec[];
  readonly projectile: FxProjectileSpec[];
}

export function recordingStage(log: FxSpecLog): FxStage {
  return {
    telegraph: (s) => void log.telegraph.push(s),
    flash: (s) => void log.flash.push(s),
    projectile: (s) => void log.projectile.push(s),
  };
}
