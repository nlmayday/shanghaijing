// The drawing surface handed to presentation modules (P1-C15). It only draws:
// there is no handle to the state layer, so a module cannot change game state.
import type { FxArea, FxPointMm } from "./types";

export type FxTelegraphShape = "circle" | "sector" | "line";

export interface FxTelegraphSpec {
  readonly shape: FxTelegraphShape;
  readonly origin: FxPointMm;
  readonly facingMdeg: number;
  readonly area: FxArea;
  readonly durationMs: number;
  readonly hostile: boolean;
  readonly colorToken: string | null;
}

export interface FxFlashSpec {
  readonly origin: FxPointMm;
  readonly radiusMm: number;
  readonly hostile: boolean;
  readonly colorToken: string | null;
}

export interface FxProjectileSpec {
  readonly from: FxPointMm;
  readonly to: FxPointMm;
  readonly durationMs: number;
  readonly hostile: boolean;
  readonly colorToken: string | null;
}

/** 程序化技能特效的公共字段（P1 v0.1）：delayMs 后开始（对齐提交时刻），持续 durationMs。 */
interface FxEffectBase {
  readonly delayMs: number;
  readonly durationMs: number;
  readonly hostile: boolean;
  readonly colorToken: string | null;
}

/** 剑光弧（arc）与扇形剑气（wave）：以 origin 为圆心、朝 facingMdeg、张角 spanMdeg。 */
export interface FxSweepSpec extends FxEffectBase {
  readonly kind: "arc" | "wave";
  readonly origin: FxPointMm;
  readonly facingMdeg: number;
  readonly radiusMm: number;
  readonly spanMdeg: number;
}

/** 冲刺拖尾：从 from 到 to，带 ghosts 个残影。 */
export interface FxTrailSpec extends FxEffectBase {
  readonly kind: "trail";
  readonly from: FxPointMm;
  readonly to: FxPointMm;
  readonly ghosts: number;
}

/** 蓄力（charge，光点向中心聚拢）与落地冲击（shockwave，几道环向外扩散并有裂纹）。 */
export interface FxBurstSpec extends FxEffectBase {
  readonly kind: "charge" | "shockwave";
  readonly origin: FxPointMm;
  readonly radiusMm: number;
}

/** 剑影环绕：count 把剑绕 origin 转，periodMs 一圈。 */
export interface FxOrbitSpec extends FxEffectBase {
  readonly kind: "orbit";
  readonly origin: FxPointMm;
  readonly radiusMm: number;
  readonly count: number;
  readonly periodMs: number;
}

export type FxEffectSpec = FxSweepSpec | FxTrailSpec | FxBurstSpec | FxOrbitSpec;

export interface FxStage {
  telegraph(spec: FxTelegraphSpec): void;
  flash(spec: FxFlashSpec): void;
  projectile(spec: FxProjectileSpec): void;
  /** 程序化技能特效（P1 v0.1）。 */
  effect(spec: FxEffectSpec): void;
}
