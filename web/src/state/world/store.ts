// 世界状态层容器（P1-C05）。订阅方式与 state/store.ts 一致：get() 取不可变快照，subscribe() 收通知。
//
// 实体表只存服务端下发的权威数据；可见实体只由快照与进入、离开消息决定，没有任何按画面或画质增减的逻辑。
// 插值（sampleEntity）是表现层换算，不改实体表。本文件不引用 PixiJS 或 DOM。
import type { Envelope } from "../../gen/shj/v1/common_pb";
import { createServerClock } from "./clock";
import { poseSample, stateFromSnapshot } from "./convert";
import { createInterpolationBuffers } from "./interpolation";
import type { PoseOp } from "./ops";
import { applyRespawnResult, applyTickUpdate } from "./update";
import type { RenderPose, WorldParams, WorldState } from "./types";

export interface WorldStore {
  get(): WorldState;
  subscribe(listener: () => void): () => void;
  /**
   * 应用一帧世界下行。localNowMs 是本地到达时刻，用于估计服务端时间。
   * 返回 true 表示状态已变化；快照之前的增量、旧 tick 或重复 tick 的增量返回 false。
   */
  applyEnvelope(envelope: Envelope, localNowMs: number): boolean;
  /** 某实体此刻应渲染的位置（落后最新帧约两个 tick 的插值）。没有数据返回 null。 */
  sampleEntity(id: bigint, localNowMs: number): RenderPose | null;
  sampleAll(localNowMs: number): ReadonlyMap<bigint, RenderPose>;
  /** 服务端 Unix 毫秒的估计，用于把绝对到期时刻（冷却、效果）换算成倒计时。 */
  serverUnixMs(localNowMs: number): number;
}

const EMPTY_STATE: WorldState = Object.freeze({
  phase: "empty",
  mapId: "",
  mapInstanceId: "",
  mapContentHash: "",
  snapshotReason: 0,
  tickHz: 0,
  serverTick: 0,
  movesTruncated: false,
  entities: new Map(),
  self: null,
});

export function createWorldStore(params: WorldParams): WorldStore {
  let state: WorldState = EMPTY_STATE;
  const listeners = new Set<() => void>();
  const clock = createServerClock(params.clockRiseSmoothingPermille);
  const buffers = createInterpolationBuffers(() => state.tickHz, params.maxSamplesPerEntity, params.maxExtrapolationMs);

  const commit = (next: WorldState, ops: readonly PoseOp[]): void => {
    for (const op of ops) {
      if (op.kind === "drop") buffers.drop(op.id);
      else buffers.push(op.id, op.sample);
    }
    state = next;
    listeners.forEach((fn) => fn());
  };

  const renderTick = (localNowMs: number): number => clock.tickAt(localNowMs) - params.interpolationDelayTicks;

  const applySnapshot = (envelope: Envelope, localNowMs: number): boolean => {
    if (envelope.payload.case !== "worldSnapshot") return false;
    const snap = envelope.payload.value;
    const tick = Number(envelope.serverTick);
    // 整表替换：旧实体与旧插值历史一并丢弃。
    buffers.clear();
    clock.reset({ tick, unixMs: Number(snap.serverTimeUnixMs), localMs: localNowMs, tickHz: snap.tickHz });
    const next = stateFromSnapshot(snap, tick);
    const ops: PoseOp[] = [...next.entities.values()].map((e) => ({ kind: "push", id: e.id, sample: poseSample(tick, e) }));
    commit(next, ops);
    return true;
  };

  const applyDelta = (envelope: Envelope, localNowMs: number): boolean => {
    if (state.phase !== "ready") return false;
    const tick = Number(envelope.serverTick);
    if (envelope.payload.case === "respawnResult") {
      commit(applyRespawnResult(state, envelope.payload.value), []);
      return true;
    }
    if (envelope.payload.case !== "worldTickUpdate" || tick <= state.serverTick) return false;
    clock.observe(tick, localNowMs);
    const r = applyTickUpdate(state, envelope.payload.value, tick);
    commit(r.state, r.ops);
    return true;
  };

  return {
    get: () => state,
    subscribe(listener) {
      listeners.add(listener);
      return () => listeners.delete(listener);
    },
    applyEnvelope: (envelope, localNowMs) =>
      envelope.payload.case === "worldSnapshot" ? applySnapshot(envelope, localNowMs) : applyDelta(envelope, localNowMs),
    sampleEntity: (id, localNowMs) => buffers.sample(id, renderTick(localNowMs)),
    sampleAll(localNowMs) {
      const tick = renderTick(localNowMs);
      const out = new Map<bigint, RenderPose>();
      for (const id of state.entities.keys()) {
        const pose = buffers.sample(id, tick);
        if (pose) out.set(id, pose);
      }
      return out;
    },
    serverUnixMs: (localNowMs) => clock.unixAt(localNowMs),
  };
}
