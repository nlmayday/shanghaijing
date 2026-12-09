// WorldTickUpdate 与 RespawnResult 的归约。顺序固定：进入、离开、移动、事件、纠正（与服务端汇总顺序一致）。
import type { RespawnResult, WorldTickUpdate } from "../../gen/shj/v1/world_pb";
import { entityFromAppearance, moveToEntityPatch, poseSample, toPosition } from "./convert";
import { applyEvents, type Reduced } from "./events";
import type { PoseOp } from "./ops";
import type { WorldEntity, WorldState } from "./types";

function enterAndLeave(state: WorldState, u: WorldTickUpdate, tick: number): Reduced {
  const entities = new Map(state.entities);
  const ops: PoseOp[] = [];
  const selfId = state.self?.entityId;
  for (const a of u.entered) {
    const e = entityFromAppearance(a);
    if (!e || e.id === selfId) continue;
    entities.set(e.id, e);
    ops.push({ kind: "drop", id: e.id }, { kind: "push", id: e.id, sample: poseSample(tick, e) });
  }
  for (const l of u.left) {
    if (entities.delete(l.entityId)) ops.push({ kind: "drop", id: l.entityId });
  }
  return { state: { ...state, entities }, ops };
}

function applyMoves(state: WorldState, u: WorldTickUpdate, tick: number): Reduced {
  const entities = new Map(state.entities);
  const ops: PoseOp[] = [];
  for (const m of u.moves) {
    const e: WorldEntity | undefined = entities.get(m.entityId);
    if (!e) continue;
    const next = { ...e, ...moveToEntityPatch(m) };
    entities.set(e.id, next);
    ops.push({ kind: "push", id: e.id, sample: poseSample(tick, next) });
  }
  return { state: { ...state, entities, movesTruncated: u.movesTruncated }, ops };
}

function applyCorrection(state: WorldState, u: WorldTickUpdate, tick: number): WorldState {
  const c = u.correction;
  if (!c || !state.self) return state;
  const position = toPosition(c.position);
  const facingMdeg = c.facing?.angleMdeg ?? state.self.facingMdeg;
  const positionTick = c.serverTick === 0n ? tick : Number(c.serverTick);
  const lastCorrection = { position, facingMdeg, reason: c.reason, lastAcceptedSeq: c.lastAcceptedSeq, tick, positionTick };
  return { ...state, self: { ...state.self, position, facingMdeg, lastCorrection } };
}

export function applyTickUpdate(state: WorldState, u: WorldTickUpdate, tick: number): Reduced {
  const a = enterAndLeave({ ...state, serverTick: tick }, u, tick);
  const b = applyMoves(a.state, u, tick);
  const c = applyEvents(b.state, u.events, tick, Number(u.serverTimeUnixMs));
  return { state: applyCorrection(c.state, u, tick), ops: [...a.ops, ...b.ops, ...c.ops] };
}

/** 复活结果：只发给本人，更新自身权威位置与生命。 */
export function applyRespawnResult(state: WorldState, r: RespawnResult): WorldState {
  if (!state.self) return state;
  return {
    ...state,
    self: {
      ...state.self,
      position: toPosition(r.position),
      facingMdeg: r.facing?.angleMdeg ?? state.self.facingMdeg,
      hp: Number(r.hp),
      hpMax: Number(r.hpMax),
      mp: Number(r.mp),
      mpMax: Number(r.mpMax),
      lifeState: r.lifeState,
      casting: null,
      respawnPointNameKey: "",
    },
  };
}
