import type { FxStage } from "./stage";
import type { FxCue, FxModule, FxRegistry } from "./types";

export type FxPlayReporter = (key: string, error: unknown) => void;

export interface FxPlayer {
  /** Never rejects: a module that fails to load or throws is reported and replaced by the default presentation. */
  play(cue: FxCue, stage: FxStage): Promise<void>;
}

function deepFreeze<T>(value: T): T {
  if (typeof value === "object" && value !== null && !Object.isFrozen(value)) {
    Object.freeze(value);
    for (const v of Object.values(value)) deepFreeze(v);
  }
  return value;
}

/**
 * Plays cues through a registry. Modules get a frozen copy of the cue (they
 * only read events) and a draw-only stage; the caller's cue is never touched.
 */
export function createFxPlayer(registry: FxRegistry<FxStage>, fallback: FxModule<FxStage>, report: FxPlayReporter): FxPlayer {
  const run = (module: FxModule<FxStage>, cue: FxCue, stage: FxStage): boolean => {
    try {
      module.play(cue, stage);
      return true;
    } catch (error: unknown) {
      report(cue.key, error);
      return false;
    }
  };
  return {
    async play(cue, stage) {
      const frozen = deepFreeze(structuredClone(cue));
      const module = await registry.resolve(cue.key);
      if (!run(module, frozen, stage) && module !== fallback) run(fallback, frozen, stage);
    },
  };
}
