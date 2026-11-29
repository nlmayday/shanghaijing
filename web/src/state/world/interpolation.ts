// 插值缓冲：每个实体保存最近几帧权威位置，按渲染 tick 取线性插值或短时外推。
// 这是表现层数据：只服务画面，不回写实体表，也不参与任何玩法判定。
import { MoveState } from "../../gen/shj/v1/world_pb";
import type { PositionMm, RenderPose } from "./types";

export interface PoseSample {
  readonly tick: number;
  readonly position: PositionMm;
  readonly facingMdeg: number;
  readonly moveState: MoveState;
  readonly speedMmS: number;
}

export interface InterpolationBuffers {
  push(id: bigint, sample: PoseSample): void;
  /** 清掉某实体的历史（离开、复活传送）。 */
  drop(id: bigint): void;
  clear(): void;
  /** renderTick 可为小数；没有该实体的数据时返回 null。 */
  sample(id: bigint, renderTick: number): RenderPose | null;
}

const FULL_TURN_MDEG = 360_000;
const HALF_TURN_MDEG = 180_000;
const MDEG_TO_RAD = Math.PI / HALF_TURN_MDEG;

const wrapMdeg = (v: number): number => ((v % FULL_TURN_MDEG) + FULL_TURN_MDEG) % FULL_TURN_MDEG;

/** 沿最短弧插值。 */
function lerpAngle(a: number, b: number, t: number): number {
  const diff = ((b - a + FULL_TURN_MDEG + HALF_TURN_MDEG) % FULL_TURN_MDEG) - HALF_TURN_MDEG;
  return Math.round(wrapMdeg(a + diff * t));
}

// +0 把 -0 归一为 0。
const roundMm = (v: number): number => Math.round(v) + 0;

function between(a: PoseSample, b: PoseSample, tick: number): RenderPose {
  const t = (tick - a.tick) / (b.tick - a.tick);
  return {
    position: {
      xMm: roundMm(a.position.xMm + (b.position.xMm - a.position.xMm) * t),
      yMm: roundMm(a.position.yMm + (b.position.yMm - a.position.yMm) * t),
    },
    facingMdeg: lerpAngle(a.facingMdeg, b.facingMdeg, t),
    extrapolated: false,
  };
}

function hold(s: PoseSample): RenderPose {
  return { position: s.position, facingMdeg: s.facingMdeg, extrapolated: false };
}

function extrapolate(last: PoseSample, tick: number, tickHz: number, maxMs: number): RenderPose {
  if (last.moveState !== MoveState.WALKING || last.speedMmS <= 0 || tickHz <= 0) return hold(last);
  const dtMs = Math.min(((tick - last.tick) * 1000) / tickHz, maxMs);
  const distMm = (last.speedMmS * dtMs) / 1000;
  const rad = last.facingMdeg * MDEG_TO_RAD;
  return {
    position: {
      xMm: roundMm(last.position.xMm + distMm * Math.cos(rad)),
      yMm: roundMm(last.position.yMm + distMm * Math.sin(rad)),
    },
    facingMdeg: last.facingMdeg,
    extrapolated: true,
  };
}

export function createInterpolationBuffers(
  tickHz: () => number,
  maxSamples: number,
  maxExtrapolationMs: number,
): InterpolationBuffers {
  // 缓冲内部可变（每 tick 每实体一次写入，避免整表复制）；对外只通过上面的接口访问，样本数组本身不可变。
  const buffers = new Map<bigint, readonly PoseSample[]>();

  return {
    push(id, sample) {
      const old = buffers.get(id) ?? [];
      const last = old[old.length - 1];
      if (last && sample.tick < last.tick) return; // 乱序的旧帧
      const base = last && sample.tick === last.tick ? old.slice(0, -1) : old;
      buffers.set(id, [...base, sample].slice(-maxSamples));
    },
    drop(id) {
      buffers.delete(id);
    },
    clear() {
      buffers.clear();
    },
    sample(id, renderTick) {
      const list = buffers.get(id);
      const first = list?.[0];
      const last = list?.[list.length - 1];
      if (!list || !first || !last) return null;
      if (renderTick <= first.tick) return hold(first);
      if (renderTick > last.tick) return extrapolate(last, renderTick, tickHz(), maxExtrapolationMs);
      for (let i = 1; i < list.length; i += 1) {
        const a = list[i - 1];
        const b = list[i];
        if (a && b && renderTick <= b.tick) return between(a, b, renderTick);
      }
      return hold(last);
    },
  };
}
