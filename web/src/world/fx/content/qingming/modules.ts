// 青冥剑修的专属表现模块（P1-F03）：只读提示、只通过舞台画，尺寸时长取 qingming-fx.json 与 fx-config.json。
import type { FxStage } from "../../stage";
import type { FxCue, FxModule } from "../../types";
import params from "./qingming-fx.json";

const flashAt = (cue: FxCue, stage: FxStage, radiusMm: number): void => {
  if (cue.origin === undefined) return;
  stage.flash({ origin: cue.origin, radiusMm, hostile: cue.hostile ?? false, colorToken: cue.colorToken ?? null });
};

const flash = (radiusMm: number): FxModule<FxStage> => ({ play: (cue, stage) => flashAt(cue, stage, radiusMm) });

/** 普攻、斩风、破军斩：在剑尖起点出一圈小闪光。 */
export const castSlash = flash(params.castSlashRadiusMm);
/** 断岳蓄力：起手处较大的蓄力闪光，预警圈由世界预警层画在目标脚下。 */
export const castCharge = flash(params.castChargeRadiusMm);
/** 剑气回环：以自身为中心的旋风闪光，半径取事件里的命中范围，没有就用配置值。 */
export const castWhirl: FxModule<FxStage> = {
  play: (cue, stage) => flashAt(cue, stage, cue.area?.radiusMm ?? params.castWhirlRadiusMm),
};
/** 青冥剑阵起手：放阵处的闪光。 */
export const castField = flash(params.castFieldRadiusMm);
/** 御剑突进、追魂剑：从施放者到目标的一道剑光。 */
export const castDash: FxModule<FxStage> = {
  play(cue, stage) {
    if (cue.origin === undefined || cue.targetPoint === undefined) return;
    stage.projectile({ from: cue.origin, to: cue.targetPoint, durationMs: params.dashStreakMs, hostile: cue.hostile ?? false, colorToken: cue.colorToken ?? null });
  },
};
/** 剑修通用命中：轻击与重击，重击更大（受击闪白与抖动在目标身上另做）。 */
export const hitLight = flash(params.hitLightRadiusMm);
export const hitHeavy = flash(params.hitHeavyRadiusMm);
/** 剑阵每跳命中。 */
export const fieldTick = flash(params.tickRadiusMm);
/** 剑阵持续区域：在放阵处画一个圈，尺寸取预警形状，时长取效果时长。 */
export const fieldZone: FxModule<FxStage> = {
  play(cue, stage) {
    if (cue.origin === undefined) return;
    stage.telegraph({
      shape: "circle",
      origin: cue.origin,
      facingMdeg: cue.facingMdeg ?? 0,
      area: cue.area ?? {},
      durationMs: cue.durationMs ?? 0,
      hostile: cue.hostile ?? false,
      colorToken: cue.colorToken ?? null,
    });
  },
};
