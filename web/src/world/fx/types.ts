// Presentation registry contract (P1-S06; P1-C15 implements default
// presentation, P1-F03 adds content modules under ./content/).
// Presentation only reads events: it never changes the state layer and
// never computes damage (AGENTS.md §6; combat-and-items.md §2 "presentation").

/** Which moment of a skill or effect a cue presents. */
export type FxCueKind = "telegraph" | "cast" | "impact" | "effect" | "zone";

/** A point in map millimetres (south-west origin, as Vec2 on the wire). */
export interface FxPointMm {
  readonly xMm: number;
  readonly yMm: number;
}

/**
 * One thing to present, built from server events. `key` is the
 * presentation key from the skill or effect configuration
 * (telegraph_asset, cast/impact/vfx/audio_cue).
 */
export interface FxCue {
  readonly kind: FxCueKind;
  readonly key: string;
  readonly sourceId: bigint;
  readonly targetIds: readonly bigint[];
  /** Server tick of the event, for alignment with interpolation. */
  readonly serverTick: bigint;
  readonly origin?: FxPointMm;
  /** Facing in millidegrees, counter-clockwise from east (Direction.angle_mdeg). */
  readonly facingMdeg?: number;
  /** Total duration for telegraphs and zones, from the cast event. */
  readonly durationMs?: number;
  /** Hit geometry from the server warning shape, millimetres and millidegrees (P1-C15). */
  readonly area?: FxArea;
  /** Where a travelling cast ends (target position), if the event gives one. */
  readonly targetPoint?: FxPointMm;
  /** True when the source is not the player's own character. */
  readonly hostile?: boolean;
  /** Colour token name from the skill's warning parameters; absent means the default by hostility. */
  readonly colorToken?: string;
  /** Cast cues: milliseconds from the cue until the server commit moment (CastStarted.windup_remaining_ms). */
  readonly commitInMs?: number;
}

/** Shape sizes of a cue; which fields matter depends on the shape. */
export interface FxArea {
  readonly radiusMm?: number;
  readonly angleMdeg?: number;
  readonly lengthMm?: number;
  readonly widthMm?: number;
}

/**
 * A presentation module. `Stage` is the drawing surface the world scene
 * hands in (defined by P1-C15); modules receive it and the cue, nothing else.
 */
export interface FxModule<Stage> {
  play(cue: FxCue, stage: Stage): void;
}

/** Lazily imports a module; each sect's modules sit in their own chunk. */
export type FxLoader<Stage> = () => Promise<FxModule<Stage>>;

/** Finds the module for a presentation key. */
export interface FxRegistry<Stage> {
  /**
   * Resolves to the registered module, or to the default presentation when
   * the key is not registered or its module fails to load. Never rejects.
   */
  resolve(key: string): Promise<FxModule<Stage>>;
}
