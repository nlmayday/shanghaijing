// 青冥剑修的专属表现模块（P1-F03；P1 v0.1 加程序化特效）：只读提示、只通过舞台画，尺寸时长取 qingming-fx.json。
// 同一个表现键可能被几个技能共用（例如普攻与破军斩），模块按事件里的判定几何区分（有扇形角的出扇形剑气），
// 不按技能编号写分支。施放类特效在提交时刻（cue.commitInMs 之后）出手。
import { facingTowardMdeg } from "./facing";
import type { FxStage } from "../../stage";
import type { FxCue, FxModule, FxPointMm } from "../../types";
import params from "./qingming-fx.json";

const FULL_CIRCLE_MDEG = 360_000;

const style = (cue: FxCue): { hostile: boolean; colorToken: string | null } => ({ hostile: cue.hostile ?? false, colorToken: cue.colorToken ?? null });
const commitIn = (cue: FxCue): number => Math.max(0, cue.commitInMs ?? 0);

const flashAt = (cue: FxCue, stage: FxStage, radiusMm: number, at: FxPointMm | undefined = cue.origin): void => {
  if (at === undefined) return;
  stage.flash({ origin: at, radiusMm, ...style(cue) });
};

const flash = (radiusMm: number): FxModule<FxStage> => ({ play: (cue, stage) => flashAt(cue, stage, radiusMm) });

/** 朝向：有目标点就指向目标，否则取事件里的朝向。 */
const facingOf = (cue: FxCue, origin: FxPointMm): number =>
  (cue.targetPoint === undefined ? null : facingTowardMdeg(origin, cue.targetPoint)) ?? cue.facingMdeg ?? 0;

/** 普攻与扇形技能共用：有扇形角的出扇形剑气（尺寸取判定范围），否则出一道剑光弧。 */
export const castSlash: FxModule<FxStage> = {
  play(cue, stage) {
    const origin = cue.origin;
    if (origin === undefined) return;
    const span = cue.area?.angleMdeg ?? 0;
    if (span > 0) {
      const facingMdeg = cue.facingMdeg ?? facingOf(cue, origin);
      const radiusMm = cue.area?.radiusMm ?? params.waveRadiusMm;
      stage.effect({ kind: "wave", origin, facingMdeg, radiusMm, spanMdeg: span, delayMs: commitIn(cue), durationMs: params.waveMs, ...style(cue) });
      stage.effect({ kind: "arc", origin, facingMdeg, radiusMm: radiusMm * 0.6, spanMdeg: span, delayMs: commitIn(cue), durationMs: params.slashMs, ...style(cue) });
      return;
    }
    stage.effect({ kind: "arc", origin, facingMdeg: facingOf(cue, origin), radiusMm: params.slashRadiusMm, spanMdeg: params.slashSpanMdeg, delayMs: commitIn(cue), durationMs: params.slashMs, ...style(cue) });
  },
};

/** 断岳：前摇里在起手处蓄力，提交时在目标处落地冲击。 */
export const castCharge: FxModule<FxStage> = {
  play(cue, stage) {
    const origin = cue.origin;
    if (origin === undefined) return;
    const windup = commitIn(cue);
    stage.effect({ kind: "charge", origin, radiusMm: params.chargeRadiusMm, delayMs: 0, durationMs: Math.max(windup, params.chargeMinMs), ...style(cue) });
    stage.effect({ kind: "shockwave", origin: cue.targetPoint ?? origin, radiusMm: params.shockRadiusMm, delayMs: windup, durationMs: params.shockMs, ...style(cue) });
  },
};

/** 剑气回环：提交时以自身为中心剑影急转一圈，外圈一道环形剑气。 */
export const castWhirl: FxModule<FxStage> = {
  play(cue, stage) {
    const origin = cue.origin;
    if (origin === undefined) return;
    const radiusMm = cue.area?.radiusMm ?? params.castWhirlRadiusMm;
    const delayMs = commitIn(cue);
    stage.effect({ kind: "orbit", origin, radiusMm: radiusMm * 0.6, count: params.whirlSwords, periodMs: params.whirlPeriodMs, delayMs, durationMs: params.whirlMs, ...style(cue) });
    stage.effect({ kind: "wave", origin, facingMdeg: 0, radiusMm, spanMdeg: FULL_CIRCLE_MDEG, delayMs, durationMs: params.whirlMs, ...style(cue) });
  },
};

/** 青冥剑阵起手：前摇里剑影在阵心环绕聚拢。 */
export const castField: FxModule<FxStage> = {
  play(cue, stage) {
    const at = cue.targetPoint ?? cue.origin;
    if (at === undefined) return;
    const durationMs = Math.max(commitIn(cue), params.chargeMinMs);
    stage.effect({ kind: "orbit", origin: at, radiusMm: params.orbitCastRadiusMm, count: params.orbitCastSwords, periodMs: params.orbitCastPeriodMs, delayMs: 0, durationMs, ...style(cue) });
    flashAt(cue, stage, params.castFieldRadiusMm, at);
  },
};

/** 御剑突进、追魂剑：提交时从施放者到目标一道带残影的冲刺拖尾。 */
export const castDash: FxModule<FxStage> = {
  play(cue, stage) {
    if (cue.origin === undefined || cue.targetPoint === undefined) return;
    stage.effect({ kind: "trail", from: cue.origin, to: cue.targetPoint, ghosts: params.trailGhosts, delayMs: commitIn(cue), durationMs: params.trailMs, ...style(cue) });
  },
};

/** 剑修通用命中：轻击与重击，重击更大（受击闪白与后仰在目标身上另做）。 */
export const hitLight = flash(params.hitLightRadiusMm);
export const hitHeavy = flash(params.hitHeavyRadiusMm);
/** 剑阵每跳命中。 */
export const fieldTick = flash(params.tickRadiusMm);
/** 剑阵持续区域：放阵处一个圈（尺寸取预警形状、时长取效果时长），剑影绕阵转。 */
export const fieldZone: FxModule<FxStage> = {
  play(cue, stage) {
    if (cue.origin === undefined) return;
    const durationMs = cue.durationMs ?? 0;
    stage.telegraph({ shape: "circle", origin: cue.origin, facingMdeg: cue.facingMdeg ?? 0, area: cue.area ?? {}, durationMs, ...style(cue) });
    const radiusMm = cue.area?.radiusMm ?? params.castFieldRadiusMm;
    stage.effect({ kind: "orbit", origin: cue.origin, radiusMm, count: params.orbitFieldSwords, periodMs: params.orbitFieldPeriodMs, delayMs: 0, durationMs, ...style(cue) });
  },
};
