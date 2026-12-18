// 本地移动预测与纠偏（P1-C06）。只预测自己的位移，不算任何权威结果。
//
// 位置是浮点毫米，对外取整。点地路径的站立与穿越按烘焙边表判定（与服务端同一条规则）；
// 方向行走按服务端 world/move 的腿在微米整数上推进，贴墙滑用 rules/geom.Slide 的逐位移植（leg.ts、slide.ts）。
// 服务端不逐帧确认位置，只在移动意图被拒或偏差过大时下发 PositionCorrection：
//   - DRIFT 且偏差不超过阈值：位置立刻对齐权威，画面上的偏差在 smoothMs 内线性收敛；
//   - 其余（超阈值，或被挡、预算、传送、位移技能等带原因的纠正）：直接回到权威位置。
// 前摇、动作锁定与死亡期间不预测位移，也不发移动意图。
import { CorrectionReason } from "../../gen/shj/v1/world_pb";
import type { PositionMm } from "../../state/world/types";
import type { BakedMap } from "./bake-types";
import { advanceLeg, startLeg, type Leg } from "./leg";
import { angleMdegOf, stepClear, type Pos } from "./step";
import type { CorrectionInput, CorrectionRecord, MoveCommand, OutgoingMove, PredictConfig, PredictNotice, Predictor, SendRecord } from "./types";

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
  | { readonly kind: "direction"; readonly angleMdeg: number }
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
/** 发帧诊断记录条数（约 20 秒的推墙段）。 */
const SEND_LOG_SIZE = 512;
const UM_PER_MM = 1000;

const mm = (p: Pos): PositionMm => ({ xMm: Math.round(p.x), yMm: Math.round(p.y) });

export function createPredictor(deps: PredictorDeps): Predictor {
  const { map, config } = deps;
  let pos: Pos = { x: 0, y: 0 };
  let facing = 0;
  let speed = 0;
  let locked = false;
  let mode: Mode = { kind: "idle" };
  /**
   * 服务端最后听到的方向（null：停着、点地或纠正后不确定）。变化还没发出去时本地照它走（2026-12-08 停步、
   * 2026-12-18 换向“乙领先”）：服务端在收到新帧之前一直按它走，发出那一刻再从当前位置起新方向，上报点就是转向点。
   */
  let heard: Extract<Mode, { kind: "direction" }> | null = null;
  let seq = 0;
  let pending: number[] = [];
  let lastSendAt = Number.NEGATIVE_INFINITY;
  /** 最近 sendWindowMs 内的发送时刻（守网关 MOVE 限流）。 */
  let recent: number[] = [];
  /** 本地状态变了、还没发给服务端（apply 只记下，tick 里按最终状态发）。 */
  let dirty = false;
  /** 服务端最后收到的是移动（方向或路径）还是停步。 */
  let reportedMoving = false;
  let offset: Pos = { x: 0, y: 0 };
  let offsetAt = 0;
  let log: readonly CorrectionRecord[] = [];
  let sendLog: readonly SendRecord[] = [];
  /**
   * 方向行走的腿（与服务端 world/move 同一模型）及它最后给出的位置对象。位置被别处改过（纠正、重置、点地路径）、
   * 方向变了或上一步被完全挡住，就在当前位置取整到毫米处起新腿，和服务端收到新方向意图时一样。
   */
  let leg: { readonly angleMdeg: number; readonly leg: Leg; readonly at: Pos } | null = null;

  const emit = (build: (seq: number) => OutgoingMove, nowMs: number): void => {
    seq = (seq + 1) >>> 0;
    pending = [...pending, seq].slice(-MAX_PENDING);
    lastSendAt = nowMs;
    recent = [...recent.filter((t) => nowMs - t < config.sendWindowMs), nowMs];
    dirty = false;
    const msg = build(seq);
    const entry: SendRecord = {
      atMs: nowMs,
      seq: msg.seq,
      kind: msg.kind,
      reported: msg.reported,
      ...(msg.kind === "direction" ? { angleMdeg: msg.angleMdeg } : {}),
      ...(msg.kind === "stop" ? { facingMdeg: msg.facingMdeg } : {}),
      posUm: { x: Math.round(pos.x * UM_PER_MM), y: Math.round(pos.y * UM_PER_MM) },
      leg: leg === null ? null : { startMm: { x: leg.leg.start.x, y: leg.leg.start.y }, angleMdeg: leg.angleMdeg, distUm: leg.leg.dist },
    };
    sendLog = [...sendLog, entry].slice(-SEND_LOG_SIZE);
    deps.send(msg);
  };

  const sendMode = (nowMs: number): void => {
    const reported = mm(pos);
    reportedMoving = true;
    heard = mode.kind === "direction" ? mode : null;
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
    reportedMoving = false;
    heard = null;
    emit((s) => ({ kind: "stop", seq: s, facingMdeg, reported }), nowMs);
  };

  /** 还要等多少毫秒才能再发一条：两条至少隔 minTurnGapMs，任意 sendWindowMs 内不超过 sendWindowMax 条。 */
  const sendWait = (nowMs: number): number => {
    const gap = config.minTurnGapMs - (nowMs - lastSendAt);
    const live = recent.filter((t) => nowMs - t < config.sendWindowMs);
    const full = live.length >= config.sendWindowMax ? (live[live.length - config.sendWindowMax] as number) + config.sendWindowMs - nowMs : 0;
    return Math.max(0, gap, full);
  };

  // 发包（总指挥 2026-12-18 换向当帧发出，替代 P1-C14 第 6 步的 70 毫秒闸门）：换向、起步、停步够 sendWait 就在本帧发；
  // 不够时变化合并、本地照 heard 走，到点按最终状态发。停着没报过移动就不发停步。网关 MOVE 每秒 20、突发 30，超出静默丢弃。
  const flush = (nowMs: number): void => {
    if (!dirty || locked || sendWait(nowMs) > 0) return;
    if (mode.kind !== "idle") sendMode(nowMs);
    else if (reportedMoving) sendStop(nowMs);
    else dirty = false;
  };

  /**
   * 移动中定期重发：方向不变时重发方向，点地走时重发路径（2026-12-15 走路卡顿：只在点地那一刻上报，
   * 走超过约 1.1 秒下一条上报就超出服务端位移预算被拒、拉回）。移动中固定频率上报是与后端约定的协议。
   */
  const reportDue = (nowMs: number): boolean =>
    mode.kind !== "idle" && !dirty && nowMs - lastSendAt >= config.reportIntervalMs && sendWait(nowMs) === 0;

  /** 重发当前路径段：只带这段里还没走到的点，终点与提交时一致（服务端按终点不变判为普通上报，不当转向）。 */
  const resendPath = (m: Extract<Mode, { kind: "path" }>, nowMs: number): void => {
    const reported = mm(pos);
    const waypoints = m.waypoints.slice(0, Math.max(1, m.segLeft));
    emit((s) => ({ kind: "path", seq: s, waypoints, reported }), nowMs);
  };

  const moveTo = (to: Pos): void => {
    if (to.x !== pos.x || to.y !== pos.y) facing = angleMdegOf(to.x - pos.x, to.y - pos.y);
    pos = to;
  };

  const walkDirection = (angleMdeg: number, dtMs: number): void => {
    const cur = leg !== null && leg.angleMdeg === angleMdeg && leg.at === pos ? leg.leg : startLeg({ x: Math.round(pos.x), y: Math.round(pos.y) }, angleMdeg);
    const adv = Math.round(speed * Math.min(dtMs, config.maxStepMs)); // 毫米/秒 × 毫秒 = 微米
    const step = advanceLeg(map, cur, adv);
    const to: Pos = { x: step.posUM.x / UM_PER_MM, y: step.posUM.y / UM_PER_MM };
    moveTo(to);
    leg = step.leg === null ? null : { angleMdeg, leg: step.leg, at: pos };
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
        // 当前段走完、还有剩余路点：接着发下一段（经发包闸门），不发 stop，服务端不会回拉。
        if (m.segLeft <= 0 && m.waypoints.length > 0) {
          dirty = true;
          flush(nowMs);
        }
      } else left = 0;
    }
    if (m.waypoints.length === 0) {
      mode = { kind: "idle" };
      dirty = true;
      flush(nowMs);
      deps.notify?.("arrived");
    }
  };

  const shownOffsetFactor = (nowMs: number): number => Math.max(0, 1 - (nowMs - offsetAt) / config.smoothMs);

  const view = (nowMs: number): { position: PositionMm; facingMdeg: number } => {
    const f = shownOffsetFactor(nowMs);
    return { position: mm({ x: pos.x + offset.x * f, y: pos.y + offset.y * f }), facingMdeg: facing };
  };

  const record = (c: CorrectionInput, errorMm: number, action: "snap" | "smooth", dropped: number, nowMs: number): void => {
    const entry: CorrectionRecord = {
      tick: c.tick,
      reason: c.reason,
      errorMm,
      action,
      lastAcceptedSeq: c.lastAcceptedSeq,
      dropped,
      position: c.position,
      facingMdeg: c.facingMdeg,
      atMs: nowMs,
    };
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
      heard = null;
      pending = [];
      offset = { x: 0, y: 0 };
      dirty = false;
      reportedMoving = false;
    },
    setSpeed(mmPerS) {
      speed = Math.max(0, mmPerS);
    },
    setLocked(next, nowMs) {
      const unlocked = locked && !next;
      locked = next;
      if (unlocked && mode.kind !== "idle") {
        dirty = true;
        flush(nowMs);
      }
    },
    apply(command: MoveCommand) {
      // 只记下最终状态，不在按键事件上逐条发：同一帧的多次变化在 tick 里合成一条。
      if (command.kind === "stop") {
        if (mode.kind !== "idle") dirty = true;
        mode = { kind: "idle" };
        return;
      }
      if (command.kind === "direction") {
        if (command.dx === 0 && command.dy === 0) return;
        const angleMdeg = angleMdegOf(command.dx, command.dy);
        if (mode.kind === "direction" && mode.angleMdeg === angleMdeg) return;
        mode = { kind: "direction", angleMdeg };
      } else {
        if (command.waypoints.length === 0) return;
        mode = { kind: "path", waypoints: [...command.waypoints], segLeft: 0 };
      }
      dirty = true;
    },
    flushNow(nowMs) {
      flush(nowMs);
      if (!dirty || locked) return 0;
      return sendWait(nowMs);
    },
    tick(dtMs, nowMs) {
      flush(nowMs);
      if (locked || speed <= 0) return;
      if (dirty && mode.kind !== "path" && !(mode.kind === "direction" && heard?.angleMdeg === mode.angleMdeg)) {
        // 换向或停步还没发出：服务端仍按 heard 走（或停着），本地照它。
        if (heard !== null) walkDirection(heard.angleMdeg, dtMs);
        return;
      }
      if (mode.kind === "idle") return;
      if (mode.kind === "path") {
        followPath(mode, (speed * Math.min(dtMs, config.maxStepMs)) / UM_PER_MM, nowMs);
        if (mode.kind === "path" && reportDue(nowMs)) resendPath(mode, nowMs);
        return;
      }
      walkDirection(mode.angleMdeg, dtMs);
      if (reportDue(nowMs)) sendMode(nowMs);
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
      if (c.reason !== CorrectionReason.DRIFT) heard = null;
      // 传送、回城、GM 移动后服务端丢弃旧位置的意图，直到从落点 1 米内上报（a/placement-guard）：还在走就马上按发包闸门补报，
      // 不等 200 毫秒的定期重发（那时可能已走出 1 米，之后的上报全被丢弃）。
      if (c.reason === CorrectionReason.TELEPORT && mode.kind !== "idle") dirty = true;
      record(c, errorMm, smooth ? "smooth" : "snap", before - pending.length, nowMs);
    },
    view,
    pendingCount: () => pending.length,
    corrections: () => log,
    sends: () => sendLog,
  };
}
