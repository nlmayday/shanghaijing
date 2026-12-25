// WorldTickUpdate 与 RespawnResult 的归约。顺序固定：进入、离开、移动、事件、纠正（与服务端汇总顺序一致）。
import { LifeState } from "../../gen/shj/v1/world_combat_pb";
import { LeaveReason, type RespawnResult, type WorldTickUpdate } from "../../gen/shj/v1/world_pb";
import interp from "./interp-config.json";
import { entityFromAppearance, moveToEntityPatch, poseSample, toPosition } from "./convert";
import { applyEvents, type Reduced } from "./events";
import type { PoseOp } from "./ops";
import type { WorldEntity, WorldState } from "./types";

/** 尸体停留的 tick 数：按快照下发的 tick 频率换算 corpseLingerMs。 */
function lingerTicks(tickHz: number): number {
  return Math.max(1, Math.ceil((interp.corpseLingerMs * tickHz) / 1000));
}

function enterAndLeave(state: WorldState, u: WorldTickUpdate, tick: number): Reduced {
  const entities = new Map(state.entities);
  const corpses = new Map(state.corpses);
  const ops: PoseOp[] = [];
  const selfId = state.self?.entityId;
  for (const [id, until] of corpses) {
    if (until > tick) continue;
    corpses.delete(id);
    if (entities.delete(id)) ops.push({ kind: "drop", id });
  }
  for (const a of u.entered) {
    const e = entityFromAppearance(a);
    if (!e || e.id === selfId) continue;
    corpses.delete(e.id);
    entities.set(e.id, e);
    ops.push({ kind: "drop", id: e.id }, { kind: "push", id: e.id, sample: poseSample(tick, e) });
  }
  for (const l of u.left) {
    const e = entities.get(l.entityId);
    if (e === undefined) continue;
    if (l.reason === LeaveReason.DIED) {
      // 服务端在死亡同一 tick 移除怪物：留作尸体播死亡动作（不可选中），到期再移除。
      const lifeState = e.lifeState === LifeState.ALIVE ? LifeState.DEATH_COMMITTED : e.lifeState;
      entities.set(e.id, { ...e, lifeState, hp: 0, casting: null });
      corpses.set(e.id, tick + lingerTicks(state.tickHz));
      continue;
    }
    entities.delete(l.entityId);
    corpses.delete(l.entityId);
    ops.push({ kind: "drop", id: l.entityId });
  }
  return { state: { ...state, entities, corpses }, ops };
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
      killer: null,
    },
  };
}
