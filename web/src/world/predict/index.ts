// 本地移动预测与纠偏对外接口（P1-C06）。只被世界懒加载模块引用，不进首屏。
import params from "./predict-config.json";
import type { PredictConfig } from "./types";

export { bindPredictor, isMoveLocked, MOVE_SPEED_STAT } from "./bind";
export { isSegmentBlocked, isStandable, parseBakedMap } from "./bake-map";
export type { BakedMap } from "./bake-types";
export { verifyPath, whiteboxFromBake } from "./nav-source";
export { simplifyPath } from "./path-simplify";
export { createPredictor, type PredictorDeps } from "./predictor";
export type * from "./types";
export { toPayload } from "./wire";

/** 表现参数的默认值（predict-config.json）。 */
export const DEFAULT_PREDICT_CONFIG: PredictConfig = {
  smoothMs: params.smoothMs,
  maxStepMs: params.maxStepMs,
  arriveRadiusMm: params.arriveRadiusMm,
  collinearEpsMm: params.collinearEpsMm,
  debugLogSize: params.debugLogSize,
  reportIntervalMs: params.reportIntervalMs,
  minTurnGapMs: params.minTurnGapMs,
  sendWindowMax: params.sendWindowMax,
  sendWindowMs: params.sendWindowMs,
};
