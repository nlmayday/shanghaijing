// 世界状态层对外接口（P1-C05）。只被世界懒加载模块引用，不进首屏。
import params from "./interp-config.json";
import { createWorldStore, type WorldStore } from "./store";
import type { WorldParams } from "./types";

export { bindWorldStore } from "./bind";
export { createWorldStore, type WorldStore } from "./store";
export type * from "./types";

/** 表现参数的默认值（interp-config.json）。tick 频率不在其中，由快照下发。 */
export const DEFAULT_WORLD_PARAMS: WorldParams = {
  interpolationDelayTicks: params.interpolationDelayTicks,
  maxExtrapolationMs: params.maxExtrapolationMs,
  maxSamplesPerEntity: params.maxSamplesPerEntity,
  clockRiseSmoothingPermille: params.clockRiseSmoothingPermille,
  maxPendingUpdates: params.maxPendingUpdates,
};

export function createDefaultWorldStore(): WorldStore {
  return createWorldStore(DEFAULT_WORLD_PARAMS);
}
