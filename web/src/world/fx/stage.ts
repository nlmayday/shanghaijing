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

export interface FxStage {
  telegraph(spec: FxTelegraphSpec): void;
  flash(spec: FxFlashSpec): void;
  projectile(spec: FxProjectileSpec): void;
}
