// 移动预测的数据形状。坐标一律是整数毫米（与协议、烘焙产物一致），方向是千分之一度（0 朝东，逆时针增加）。
import type { CorrectionReason } from "../../gen/shj/v1/world_pb";
import type { PositionMm } from "../../state/world/types";

export interface PredictConfig {
  readonly smoothMs: number;
  /** 单次推进的时间上限，防止切后台回来一步跨过大段距离。 */
  readonly maxStepMs: number;
  readonly arriveRadiusMm: number;
  /** 点地路径简化时，中间点偏离直线不超过它就算共线（毫米）。 */
  readonly collinearEpsMm: number;
  readonly debugLogSize: number;
  /** 方向不变时定期重发的间隔（毫秒），不按 tick 频率（P1-C14 第 6 步回拉）。 */
  readonly reportIntervalMs: number;
  /** 两条移动消息的最小间隔（毫秒）；够了当帧发出，不够时变化先记下，本地照服务端最后听到的状态走。 */
  readonly minTurnGapMs: number;
  /** 任意 sendWindowMs 毫秒内最多发 sendWindowMax 条移动消息（含定期重发），守在网关 MOVE 限流之内。 */
  readonly sendWindowMax: number;
  readonly sendWindowMs: number;
}

/** 输入层产出的移动指令（世界坐标，方向为单位向量）。 */
export type MoveCommand =
  | { readonly kind: "direction"; readonly dx: number; readonly dy: number }
  | { readonly kind: "path"; readonly waypoints: readonly PositionMm[] }
  | { readonly kind: "stop" };

/** 要发给服务端的移动消息，由 wire.ts 转成协议负载。seq 按连接递增。 */
export type OutgoingMove =
  | { readonly kind: "direction"; readonly seq: number; readonly angleMdeg: number; readonly reported: PositionMm }
  | { readonly kind: "path"; readonly seq: number; readonly waypoints: readonly PositionMm[]; readonly reported: PositionMm }
  | { readonly kind: "stop"; readonly seq: number; readonly facingMdeg: number; readonly reported: PositionMm };

export type PredictNotice = "arrived" | "blocked";

export interface CorrectionInput {
  readonly position: PositionMm;
  readonly facingMdeg: number;
  readonly reason: CorrectionReason;
  readonly lastAcceptedSeq: number;
  readonly tick: number;
}

export interface CorrectionRecord {
  readonly tick: number;
  readonly reason: CorrectionReason;
  /** 纠正到来时预测位置与权威位置的距离。 */
  readonly errorMm: number;
  readonly action: "snap" | "smooth";
  readonly lastAcceptedSeq: number;
  /** 被确认而丢弃的未确认输入个数。 */
  readonly dropped: number;
  /** 纠正给出的权威位置与朝向、本地收到的时刻（诊断读数，2026-12-18 贴墙 BLOCKED 排查）。 */
  readonly position: PositionMm;
  readonly facingMdeg: number;
  readonly atMs: number;
}

/** 一次发出的移动消息与当时的本地预测（诊断读数，不影响行为）。 */
export interface SendRecord {
  readonly atMs: number;
  readonly seq: number;
  readonly kind: OutgoingMove["kind"];
  readonly reported: PositionMm;
  readonly angleMdeg?: number;
  readonly facingMdeg?: number;
  /** 发出时本地预测位置（微米，未取整到毫米）。 */
  readonly posUm: { readonly x: number; readonly y: number };
  /** 当时方向行走的腿：起点（整毫米）、角度、已走微米；没有腿为 null。 */
  readonly leg: { readonly startMm: { readonly x: number; readonly y: number }; readonly angleMdeg: number; readonly distUm: number } | null;
}

export interface PredictView {
  readonly position: PositionMm;
  readonly facingMdeg: number;
}

export interface Predictor {
  /** 用权威位置重置（进入世界、重连快照、复活）。 */
  reset(position: PositionMm, facingMdeg: number): void;
  setSpeed(mmPerS: number): void;
  /** 前摇、动作锁定、死亡期间为 true：不预测位移，也不向服务端发移动意图。 */
  setLocked(locked: boolean, nowMs: number): void;
  /** 移动指令：离上一条够 minTurnGapMs 且发送窗口未满就在本帧发，否则记下、在之后的 tick 里按最终状态发。 */
  apply(command: MoveCommand, nowMs: number): void;
  /**
   * 不等下一帧，马上按发包闸门发出未发的变化（失焦停步：切后台后没有帧）。
   * 返回还要等多少毫秒才能发（闸门未到）；0 表示已发出或没有要发的。
   */
  flushNow(nowMs: number): number;
  /** 每帧调用：推进预测，并补发被合并的变化与定期重发。 */
  tick(dtMs: number, nowMs: number): void;
  onCorrection(c: CorrectionInput, nowMs: number): void;
  /** 此刻应渲染的自身位置（含纠正后的平滑偏移）。 */
  view(nowMs: number): PredictView;
  /** 未被服务端确认的移动消息个数。 */
  pendingCount(): number;
  /** 最近的位置纠正记录（新的在后），供调试面板显示原因码。 */
  corrections(): readonly CorrectionRecord[];
  /** 最近发出的移动消息（诊断读数）。 */
  sends(): readonly SendRecord[];
}
