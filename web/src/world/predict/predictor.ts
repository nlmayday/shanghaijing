// 本地移动预测与纠偏（P1-C06）。只预测自己的位移，不算任何权威结果。
//
// 位置是浮点毫米，对外取整。站立与穿越按烘焙边表判定（与服务端同一条规则）。
// 服务端不逐帧确认位置，只在移动意图被拒或偏差过大时下发 PositionCorrection：
//   - DRIFT 且偏差不超过阈值：位置立刻对齐权威，画面上的偏差在 smoothMs 内线性收敛；
//   - 其余（超阈值，或被挡、预算、传送、位移技能等带原因的纠正）：直接回到权威位置。
// 前摇、动作锁定与死亡期间不预测位移，也不发移动意图。
import { CorrectionReason } from "../../gen/shj/v1/world_pb";
import type { PositionMm } from "../../state/world/types";
import type { BakedMap } from "./bake-types";
import { angleMdegOf, stepClear, unitOfAngle, walkDirection, type Pos } from "./step";
import type { CorrectionInput, CorrectionRecord, MoveCommand, OutgoingMove, PredictConfig, PredictNotice, Predictor } from "./types";

export interface PredictorDeps {
  readonly map: BakedMap;
  readonly config: PredictConfig;
  /**
   * 纠偏阈值（毫米）：预测位置与权威位置偏差超过它直接回到权威位置，否则平滑收敛。
   * 取握手下发值（DEC-2026-120②），每次纠正时读，重连后的新值即时生效；null（没有握手）时一律直接回位。
   */
  readonly correctionThresholdMm: () => number | null;
  /** 握手下发的折线最多路点数（DEC-2026-129）；0 表示不限；不传按不限。每次提交时读，重连后的新值即时生效。 */
  readonly pathMaxPoints?: () => number;
  readonly send: (message: OutgoingMove) => void;
  readonly notify?: (notice: PredictNotice) => void;
}

type Mode =
  | { readonly kind: "idle" }
  | { readonly kind: "direction"; readonly angleMdeg: number; readonly ux: number; readonly uy: number }
  /** waypoints 是本地要走的全部剩余路点；segLeft 是已提交给服务端的当前段里还没走到的点数。 */
  | { readonly kind: "path"; waypoints: PositionMm[]; segLeft: number };

/** 这些纠正说明本地路径已不成立：取消点地路径。 */
const CANCELS_PATH: ReadonlySet<CorrectionReason> = new Set([
  CorrectionReason.BUDGET,
  CorrectionReason.JUMP,
  CorrectionReason.BLOCKED,
  CorrectionReason.OUT_OF_BOUNDS,
  CorrectionReason.ACTION_LOCKED,
  CorrectionReason.DEAD,
  CorrectionReason.TELEPORT,
]);

const MAX_PENDING = 64;
const MS_PER_S = 1000;

const mm = (p: Pos): PositionMm => ({ xMm: Math.round(p.x), yMm: Math.round(p.y) });

export function createPredictor(deps: PredictorDeps): Predictor {
  const { map, config } = deps;
  let pos: Pos = { x: 0, y: 0 };
  let facing = 0;
  let speed = 0;
  let locked = false;
  let tickHz = 0;
  let mode: Mode = { kind: "idle" };
  let seq = 0;
  let pending: number[] = [];
  let lastSendAt = 0;
  let offset: Pos = { x: 0, y: 0 };
  let offsetAt = 0;
  let log: readonly CorrectionRecord[] = [];

  const emit = (build: (seq: number) => OutgoingMove, nowMs: number): void => {
    seq = (seq + 1) >>> 0;
    pending = [...pending, seq].slice(-MAX_PENDING);
    lastSendAt = nowMs;
    deps.send(build(seq));
  };

  const sendMode = (nowMs: number): void => {
    const reported = mm(pos);
    if (mode.kind === "direction") {
      const angleMdeg = mode.angleMdeg;
      emit((s) => ({ kind: "direction", seq: s, angleMdeg, reported }), nowMs);
    } else if (mode.kind === "path") {
      // 提交点数受握手下发的 path_max_points 限制，0 或没有给出视为不限（DEC-2026-129）。
      const limit = deps.pathMaxPoints?.() ?? 0;
      const waypoints = limit > 0 ? mode.waypoints.slice(0, limit) : [...mode.waypoints];
      mode.segLeft = waypoints.length;
      emit((s) => ({ kind: "path", seq: s, waypoints, reported }), nowMs);
    }
  };

  const sendStop = (nowMs: number): void => {
    const reported = mm(pos);
    const facingMdeg = facing;
    emit((s) => ({ kind: "stop", seq: s, facingMdeg, reported }), nowMs);
  };

  const moveTo = (to: Pos): void => {
    if (to.x !== pos.x || to.y !== pos.y) facing = angleMdegOf(to.x - pos.x, to.y - pos.y);
    pos = to;
  };

  const followPath = (m: Extract<Mode, { kind: "path" }>, dist: number, nowMs: number): void => {
    let left = dist;
    while (left > 0 && m.waypoints.length > 0) {
      const wp = m.waypoints[0] as PositionMm;
      const d = Math.hypot(wp.xMm - pos.x, wp.yMm - pos.y);
      const arrive = d <= left || d <= config.arriveRadiusMm;
      const next: Pos = arrive ? { x: wp.xMm, y: wp.yMm } : { x: pos.x + ((wp.xMm - pos.x) / d) * left, y: pos.y + ((wp.yMm - pos.y) / d) * left };
      if (!stepClear(map, pos, next)) {
        mode = { kind: "idle" };
        deps.notify?.("blocked");
        return;
      }
      moveTo(next);
      left -= Math.min(d, left);
      if (arrive) {
        m.waypoints.shift();
        m.segLeft -= 1;
        // 当前段走完、还有剩余路点：从此刻位置接着发下一段，不发 stop，服务端不会回拉。
        if (m.segLeft <= 0 && m.waypoints.length > 0 && !locked) sendMode(nowMs);
      } else left = 0;
    }
    if (m.waypoints.length === 0) {
      mode = { kind: "idle" };
      sendStop(nowMs);
      deps.notify?.("arrived");
    }
  };

  const shownOffsetFactor = (nowMs: number): number => Math.max(0, 1 - (nowMs - offsetAt) / config.smoothMs);

  const view = (nowMs: number): { position: PositionMm; facingMdeg: number } => {
    const f = shownOffsetFactor(nowMs);
    return { position: mm({ x: pos.x + offset.x * f, y: pos.y + offset.y * f }), facingMdeg: facing };
  };

  const record = (c: CorrectionInput, errorMm: number, action: "snap" | "smooth", dropped: number): void => {
    const entry: CorrectionRecord = { tick: c.tick, reason: c.reason, errorMm, action, lastAcceptedSeq: c.lastAcceptedSeq, dropped };
    log = [...log, entry].slice(-config.debugLogSize);
  };

  const applyModeEffects = (reason: CorrectionReason): void => {
    if (reason === CorrectionReason.DEAD) mode = { kind: "idle" };
    else if (CANCELS_PATH.has(reason) && mode.kind === "path") mode = { kind: "idle" };
  };

  return {
    reset(position, facingMdeg) {
      pos = { x: position.xMm, y: position.yMm };
      facing = facingMdeg;
      mode = { kind: "idle" };
      pending = [];
      offset = { x: 0, y: 0 };
    },
    setSpeed(mmPerS) {
      speed = Math.max(0, mmPerS);
    },
    setLocked(next, nowMs) {
      const unlocked = locked && !next;
      locked = next;
      if (unlocked && mode.kind !== "idle") sendMode(nowMs);
    },
    setTickHz(hz) {
      tickHz = hz;
    },
    apply(command: MoveCommand, nowMs) {
      if (command.kind === "stop") {
        const wasMoving = mode.kind !== "idle";
        mode = { kind: "idle" };
        if (wasMoving && !locked) sendStop(nowMs);
        return;
      }
      if (command.kind === "direction") {
        if (command.dx === 0 && command.dy === 0) return;
        const angleMdeg = angleMdegOf(command.dx, command.dy);
        const u = unitOfAngle(angleMdeg);
        mode = { kind: "direction", angleMdeg, ux: u.x, uy: u.y };
      } else {
        if (command.waypoints.length === 0) return;
        mode = { kind: "path", waypoints: [...command.waypoints], segLeft: 0 };
      }
      if (!locked) sendMode(nowMs);
    },
    tick(dtMs, nowMs) {
      if (locked || speed <= 0 || mode.kind === "idle") return;
      const dist = (speed * Math.min(dtMs, config.maxStepMs)) / MS_PER_S;
      if (mode.kind === "path") {
        followPath(mode, dist, nowMs);
        return;
      }
      moveTo(walkDirection(map, pos, mode.ux, mode.uy, dist));
      if (tickHz > 0 && nowMs - lastSendAt >= MS_PER_S / tickHz) sendMode(nowMs);
    },
    onCorrection(c, nowMs) {
      const before = pending.length;
      pending = pending.filter((s) => s > c.lastAcceptedSeq);
      const errorMm = Math.round(Math.hypot(pos.x - c.position.xMm, pos.y - c.position.yMm));
      const threshold = deps.correctionThresholdMm();
      const smooth = c.reason === CorrectionReason.DRIFT && threshold !== null && errorMm <= threshold;
      const shown = view(nowMs).position;
      pos = { x: c.position.xMm, y: c.position.yMm };
      facing = c.facingMdeg;
      offset = smooth ? { x: shown.xMm - pos.x, y: shown.yMm - pos.y } : { x: 0, y: 0 };
      offsetAt = nowMs;
      applyModeEffects(c.reason);
      record(c, errorMm, smooth ? "smooth" : "snap", before - pending.length);
    },
    view,
    pendingCount: () => pending.length,
    corrections: () => log,
  };
}
