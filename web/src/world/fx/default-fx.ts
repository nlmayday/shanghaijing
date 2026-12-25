import config from "./fx-config.json";
import type { FxStage, FxTelegraphShape } from "./stage";
import type { FxArea, FxCue, FxModule, FxPointMm } from "./types";

const MM_PER_M = 1000;
const TELEGRAPH_PREFIX = "fx_telegraph_";
const SHAPES: readonly FxTelegraphShape[] = ["circle", "sector", "line"];

/** 区域预警的边缘类型（P2-C15，fx_telegraph_zone_<名字>，键名经后端登记，DEC-153）：只换轮廓画法，形状仍按几何推断。 */
export type TelegraphZone = "poison" | "fire" | "heal";
export const TELEGRAPH_ZONES: readonly TelegraphZone[] = ["poison", "fire", "heal"];

/** 预警条目 fx_telegraph_circle/sector/line 对应形状；别的键按几何推断（有长度是线，有角度是扇形，其余是圆）。 */
function shapeOf(key: string, area: FxArea): FxTelegraphShape {
  const named = SHAPES.find((s) => key === `${TELEGRAPH_PREFIX}${s}`);
  if (named !== undefined) return named;
  if (area.lengthMm !== undefined) return "line";
  return area.angleMdeg !== undefined ? "sector" : "circle";
}

const clamp = (n: number, lo: number, hi: number): number => Math.min(hi, Math.max(lo, n));

function projectileMs(from: FxPointMm, to: FxPointMm): number {
  const meters = Math.hypot(to.xMm - from.xMm, to.yMm - from.yMm) / MM_PER_M;
  return clamp(Math.round(meters * config.projectileMsPerMeter), config.projectileMinMs, config.projectileMaxMs);
}

function telegraph(cue: FxCue, stage: FxStage): void {
  if (cue.origin === undefined) return;
  const area = cue.area ?? {};
  stage.telegraph({
    shape: shapeOf(cue.key, area),
    origin: cue.origin,
    facingMdeg: cue.facingMdeg ?? 0,
    area,
    durationMs: cue.durationMs ?? 0,
    hostile: cue.hostile ?? false,
    colorToken: cue.colorToken ?? null,
  });
}

/**
 * 没有登记表现键时用的默认表现：前摇范围、弹道或范围闪光。命中数字不在这里，
 * 由伤害数字层按 DamageDealt 画（C11）。尺寸、时长、颜色都取自事件与技能预警参数。
 */
export function createDefaultFx(): FxModule<FxStage> {
  return {
    play(cue, stage) {
      const hostile = cue.hostile ?? false;
      const colorToken = cue.colorToken ?? null;
      switch (cue.kind) {
        case "telegraph":
        case "zone":
          telegraph(cue, stage);
          return;
        case "cast":
          if (cue.origin !== undefined && cue.targetPoint !== undefined) {
            stage.projectile({ from: cue.origin, to: cue.targetPoint, durationMs: projectileMs(cue.origin, cue.targetPoint), hostile, colorToken });
          }
          return;
        case "impact":
          if (cue.origin !== undefined) stage.flash({ origin: cue.origin, radiusMm: cue.area?.radiusMm ?? config.flashRadiusMm, hostile, colorToken });
          return;
        case "effect":
          return;
      }
    },
  };
}
