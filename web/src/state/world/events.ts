// 世界事件对状态的更新。事件按服务端顺序逐个应用；这里只把服务端给的结果写进状态，
// 不计算伤害、冷却或属性（AGENTS.md §4、§6）。
import type { GroundWarning } from "../../gen/shj/v1/world_combat_pb";
import type { SelfSkillsChanged, WorldEvent } from "../../gen/shj/v1/world_pb";
import { LifeState, type CastStarted, type EffectState, type SkillDamageSync } from "../../gen/shj/v1/world_combat_pb";
import { EntityFlag, MoveState } from "../../gen/shj/v1/world_pb";
import { cultivationOf, escortOf, manualSwitchOf, poseSample, regionBossWindowOf, toPosition, tutorialOf } from "./convert";
import { mapViewOf } from "./map-view";
import type { PoseOp } from "./ops";
import type { ChannelEnd, DeathKiller, SelfStatus, WorldEntity, WorldState } from "./types";
import { ChannelInterruptReason, ChannelKind, type QuestTrack, type QuestTrackerUpdate } from "../../gen/shj/v1/world_progress_pb";
import type { GroundDropRemoveReason } from "../../gen/shj/v1/world_loot_pb";

export interface Reduced {
  readonly state: WorldState;
  readonly ops: readonly PoseOp[];
}

/** 自己与其他实体共有的战斗相关字段。 */
interface Combatant {
  readonly lifeState: LifeState;
  readonly hp: number;
  readonly hpMax: number;
  readonly shieldTotal: number;
  readonly effects: readonly EffectState[];
  readonly casting: CastStarted | null;
}

/** 对指定实体（可能是自己）套用补丁；找不到返回原状态。 */
function patch(state: WorldState, id: bigint, p: Partial<Combatant>, selfOnly?: Partial<SelfStatus>): WorldState {
  if (state.self && state.self.entityId === id) {
    return { ...state, self: { ...state.self, ...p, ...selfOnly } };
  }
  const e = state.entities.get(id);
  if (!e) return state;
  return { ...state, entities: new Map(state.entities).set(id, { ...e, ...p }) };
}

/** 击杀者：死亡那一刻在视野里的实体（环境致死为 0、不在视野里都记为 null）。 */
function killerOf(state: WorldState, id: bigint): DeathKiller | null {
  const e = id === 0n ? undefined : state.entities.get(id);
  return e === undefined ? null : { kind: e.kind, name: e.name, templateId: e.templateId };
}

/** 只对自己生效的补丁（读条状态只记自己的）；别人的事件原样返回。 */
/** 记下新的地面预警，顺带清掉已过生效时刻的旧预警（没有结束事件，P2-C23）。 */
function addWarning(map: ReadonlyMap<bigint, GroundWarning>, w: GroundWarning, atUnixMs: number): ReadonlyMap<bigint, GroundWarning> {
  const next = new Map([...map].filter(([, old]) => Number(old.landsAtUnixMs) > atUnixMs));
  return next.set(w.warningId, w);
}

function patchSelf(state: WorldState, id: bigint, p: Partial<SelfStatus>): WorldState {
  return state.self && state.self.entityId === id ? { ...state, self: { ...state.self, ...p } } : state;
}

/** 读条结束：清掉进行中的读条，记下结果；回城类读条带冷却时更新回城冷却（服务端给 0 表示没有冷却，保留原值）。 */
function endChannel(state: WorldState, id: bigint, end: ChannelEnd): WorldState {
  const self = state.self;
  if (!self || self.entityId !== id) return state;
  const recall = end.kind === ChannelKind.RECALL && end.cooldownReadyAtUnixMs > 0;
  return patchSelf(state, id, { channel: null, lastChannelEnd: end, ...(recall ? { recallReadyAtUnixMs: end.cooldownReadyAtUnixMs } : {}) });
}

function combatantOf(state: WorldState, id: bigint): Combatant | null {
  if (state.self && state.self.entityId === id) return state.self;
  return state.entities.get(id) ?? null;
}

function removeDrop(state: WorldState, dropId: string, reason: GroundDropRemoveReason, tick: number): WorldState {
  const lastDropRemoved = { dropId, reason, tick };
  if (!state.groundDrops.has(dropId)) return { ...state, lastDropRemoved };
  const groundDrops = new Map(state.groundDrops);
  groundDrops.delete(dropId);
  return { ...state, groundDrops, lastDropRemoved };
}

function applyOne(state: WorldState, ev: WorldEvent, tick: number, atUnixMs: number): Reduced {
  const none = (s: WorldState): Reduced => ({ state: s, ops: [] });
  const body = ev.event;
  switch (body.case) {
    case "castStarted":
      return none(patch(state, body.value.casterEntityId, { casting: body.value }));
    case "skillResolved": {
      const { casterEntityId, rootEventId } = body.value;
      const cur = combatantOf(state, casterEntityId)?.casting;
      return none(cur && cur.rootEventId === rootEventId ? patch(state, casterEntityId, { casting: null }) : state);
    }
    case "damageDealt":
      return none(
        patch(state, body.value.targetEntityId, {
          hp: Number(body.value.targetHpAfter),
          shieldTotal: Number(body.value.targetShieldAfter),
        }),
      );
    case "channelStarted":
      return none(patchSelf(state, body.value.entityId, { channel: body.value, lastChannelEnd: null }));
    case "channelInterrupted": {
      const { entityId, kind, reason, cooldownReadyAtUnixMs } = body.value;
      return none(endChannel(state, entityId, { outcome: "interrupted", kind, reason, cooldownReadyAtUnixMs: Number(cooldownReadyAtUnixMs), atUnixMs }));
    }
    case "channelCompleted": {
      const { entityId, kind, cooldownReadyAtUnixMs } = body.value;
      return none(endChannel(state, entityId, { outcome: "completed", kind, reason: ChannelInterruptReason.UNSPECIFIED, cooldownReadyAtUnixMs: Number(cooldownReadyAtUnixMs), atUnixMs }));
    }
    case "entityFlagsChanged": {
      // flags 是变化后的全集：没有的位就是已解除。
      const { entityId, flags } = body.value;
      const inSafeZone = flags.includes(EntityFlag.IN_SAFE_ZONE);
      if (state.self?.entityId === entityId) return none({ ...state, self: { ...state.self, inSafeZone } });
      const e = state.entities.get(entityId);
      if (!e) return none(state);
      return none({ ...state, entities: new Map(state.entities).set(entityId, { ...e, inSafeZone, returning: flags.includes(EntityFlag.RETURNING), inCombat: flags.includes(EntityFlag.IN_COMBAT) }) });
    }
    case "healDone":
      return none(patch(state, body.value.targetEntityId, { hp: Number(body.value.targetHpAfter) }));
    case "effectApplied": {
      const fx = body.value.effect;
      if (!fx) return none(state);
      const cur = combatantOf(state, fx.targetEntityId);
      if (!cur) return none(state);
      const effects = [...cur.effects.filter((x) => x.instanceId !== fx.instanceId), fx];
      return none(patch(state, fx.targetEntityId, { effects }));
    }
    case "effectRemoved": {
      const cur = combatantOf(state, body.value.targetEntityId);
      if (!cur) return none(state);
      const effects = cur.effects.filter((x) => x.instanceId !== body.value.instanceId);
      return none(patch(state, body.value.targetEntityId, { effects }));
    }
    case "shieldChanged": {
      // 护盾吸收与增减（P2-C12 护盾条）：宿主总量与该护盾效果的剩余量都取服务端值。
      const { entityId, effectInstanceId, shieldRemaining, shieldTotal } = body.value;
      const cur = combatantOf(state, entityId);
      if (!cur) return none(state);
      const effects = cur.effects.map((x) => (x.instanceId === effectInstanceId ? { ...x, shieldRemaining } : x));
      return none(patch(state, entityId, { shieldTotal: Number(shieldTotal), effects }));
    }
    case "resourceSync":
      return none(resourceSync(state, body.value));
    case "cooldownSync": {
      if (!state.self) return none(state);
      const cooldowns = new Map(state.self.cooldowns);
      for (const c of body.value.cooldowns) {
        cooldowns.set(c.skillId, { readyAtUnixMs: Number(c.readyAtUnixMs), totalMs: c.totalMs });
      }
      return none({ ...state, self: { ...state.self, cooldowns } });
    }
    case "attributesSync": {
      const version = Number(body.value.panelVersion);
      if (!state.self || version < state.self.panelVersion) return none(state);
      const stats = new Map(state.self.stats);
      for (const s of body.value.stats) stats.set(s.statId, Number(s.value));
      // 有效移速是完整值，整体替换（后端 9f3f10b）。
      const effectiveMoveSpeedMmS = Number(body.value.effectiveMoveSpeedMmS);
      return none({ ...state, self: { ...state.self, stats, effectiveMoveSpeedMmS, panelVersion: version } });
    }
    case "entityDied":
      return none(
        patch(
          state,
          body.value.entityId,
          { lifeState: body.value.lifeState, casting: null },
          { respawnableAtUnixMs: Number(body.value.respawnableAtUnixMs), respawnPointNameKey: body.value.respawnPointNameKey, killer: killerOf(state, body.value.killerEntityId) },
        ),
      );
    case "entityRespawned":
      return respawned(state, body.value, tick);
    case "selfCombatState": {
      // 私有事件（P2-S07f）：进入战斗、脱战时刻推后、脱战或死亡时各发一次。
      if (state.self === null) return none(state);
      const { inCombat, leavesCombatAtUnixMs } = body.value;
      return none({ ...state, self: { ...state.self, inCombat, leavesCombatAtUnixMs: inCombat ? Number(leavesCombatAtUnixMs) : 0 } });
    }
    case "selfSkillsChanged":
      return none(state.self ? { ...state, self: selfWithSkills(state.self, body.value) } : state);
    case "skillDamageSync":
      return none(state.self ? { ...state, self: withDamageRanges(state.self, body.value) } : state);
    case "cultivationChanged": {
      const c = body.value.state;
      if (!state.self || c === undefined) return none(state);
      return none({ ...state, self: { ...state.self, cultivation: cultivationOf(c) } });
    }
    case "realmNodeChanged": {
      const v = body.value;
      if (!state.self) return none(state);
      const lastNodeUp = { fromNode: v.fromNode, toNode: v.toNode, unlockIds: v.unlockIds, nameKey: v.nameKey, tick, statsBefore: state.self.stats };
      const cultivation = v.state === undefined ? state.self.cultivation : cultivationOf(v.state);
      return none({ ...state, self: { ...state.self, realmNode: v.toNode, cultivation, lastNodeUp } });
    }
    case "questTrackerUpdate": {
      if (!state.self) return none(state);
      return none({ ...state, self: { ...state.self, quests: mergeQuests(state.self.quests, body.value) } });
    }
    case "tutorialStepUpdate":
      return none(state.self ? { ...state, self: { ...state.self, tutorial: tutorialOf(body.value) } } : state);
    case "moveLockSync":
      return none(state.self ? { ...state, self: { ...state.self, moveLocks: body.value.reasons } } : state);
    case "groundDropUpsert":
      return none({ ...state, groundDrops: new Map(state.groundDrops).set(body.value.dropId, body.value) });
    case "groundWarning":
      return none({ ...state, groundWarnings: addWarning(state.groundWarnings, body.value, atUnixMs) });
    case "bossPhaseChanged": {
      const { entityId, phaseIndex, phaseId, phaseCount, hpThresholdBps } = body.value;
      const bossPhases = new Map(state.bossPhases).set(entityId, { phaseIndex, phaseId, phaseCount, hpThresholdBps });
      // 实体的当前阶段同时更新（S07g：外观给的是进视野时的实时值，之后靠这个事件）。
      const e = state.entities.get(entityId);
      return none({ ...state, bossPhases, ...(e ? { entities: new Map(state.entities).set(entityId, { ...e, phaseIndex }) } : {}) });
    }
    case "contributionHint": {
      const { monsterEntityId, eligible, contributionBps, thresholdBps } = body.value;
      return none({ ...state, contribution: { monsterEntityId, eligible, contributionBps, thresholdBps } });
    }
    case "regionBossWindow":
      return none({ ...state, regionBossWindows: new Map(state.regionBossWindows).set(body.value.poolId, regionBossWindowOf(body.value)) });
    case "groundAreaUpsert":
      return none({ ...state, groundAreas: new Map(state.groundAreas).set(body.value.areaId, body.value) });
    case "groundAreaRemoved":
      return none(withoutGroundArea(state, body.value.areaId));
    case "skillRecastWindow":
      return none(state.self ? { ...state, self: withRecastWindow(state.self, body.value.skillId, Number(body.value.expiresAtUnixMs)) } : state);
    case "mapView":
      return none({ ...state, mapView: mapViewOf(body.value) });
    case "escortStateChanged":
      return none({ ...state, escort: escortOf(body.value, atUnixMs) });
    case "groundDropRemoved":
      return none(removeDrop(state, body.value.dropId, body.value.reason, tick));
    default:
      return none(state);
  }
}

/** 地面区域到期、提前结束或离开视野：去掉；没有这块区域原样返回。 */
function withoutGroundArea(state: WorldState, areaId: bigint): WorldState {
  if (!state.groundAreas.has(areaId)) return state;
  const groundAreas = new Map(state.groundAreas);
  groundAreas.delete(areaId);
  return { ...state, groundAreas };
}

/** 二段释放窗口：到期时刻大于 0 为打开（覆盖），0 为关闭（去掉）。 */
function withRecastWindow(self: SelfStatus, skillId: string, expiresAtUnixMs: number): SelfStatus {
  const recastWindows = new Map(self.recastWindows);
  if (expiresAtUnixMs > 0) recastWindows.set(skillId, expiresAtUnixMs);
  else recastWindows.delete(skillId);
  return { ...self, recastWindows };
}

/** 预计伤害同步：按 skill_id 替换 SkillDisplay 的伤害上下限；比已有面板版本旧的整条丢弃，没有显示数据的技能忽略。 */
function withDamageRanges(self: SelfStatus, sync: SkillDamageSync): SelfStatus {
  if (Number(sync.panelVersion) < self.panelVersion) return self;
  const skills = new Map(self.skills);
  for (const r of sync.ranges) {
    const d = skills.get(r.skillId);
    if (d !== undefined) skills.set(r.skillId, { ...d, damageMin: r.damageMin, damageMax: r.damageMax });
  }
  return { ...self, skills };
}

/** 技能栏相关字段整体替换（都是完整值，不合并旧内容）。 */
function selfWithSkills(self: SelfStatus, c: SelfSkillsChanged): SelfStatus {
  return {
    ...self,
    manualId: c.manualId,
    basicAttackSkillId: c.basicAttackSkillId,
    equippedSkillIds: c.equippedSkillIds,
    unlockedSkillIds: c.unlockedSkillIds,
    skills: new Map(c.skills.map((d) => [d.skillId, d])),
    manualSwitch: c.manualSwitch === undefined ? self.manualSwitch : manualSwitchOf(c.manualSwitch),
    manuals: c.manuals,
    slotUnlockNodes: c.slotUnlockNodes,
  };
}

function resourceSync(
  state: WorldState,
  r: { entityId: bigint; hp: bigint; hpMax: bigint; mp: bigint; mpMax: bigint; shieldTotal: bigint; resources: readonly { resourceId: string; value: bigint; max: bigint }[] },
): WorldState {
  const base = { hp: Number(r.hp), hpMax: Number(r.hpMax), shieldTotal: Number(r.shieldTotal) };
  if (state.self && state.self.entityId === r.entityId) {
    // 非命中的生命变化（回满、治疗、复活，后端 b697a2b）不带灵力：mp_max 为 0、resources 为空时不动灵力与资源。
    const mana = r.mpMax > 0n ? { mp: Number(r.mp), mpMax: Number(r.mpMax) } : {};
    const resources = r.resources.length > 0 ? { resources: new Map(r.resources.map((x) => [x.resourceId, { value: Number(x.value), max: Number(x.max) }])) } : {};
    return patch(state, r.entityId, base, { ...mana, ...resources });
  }
  return patch(state, r.entityId, base);
}

function respawned(
  state: WorldState,
  r: { entityId: bigint; position?: { xMm: number; yMm: number } | undefined; facing?: { angleMdeg: number } | undefined; hp: bigint; hpMax: bigint },
  tick: number,
): Reduced {
  const e: WorldEntity | undefined = state.entities.get(r.entityId);
  if (!e) return { state, ops: [] };
  const next: WorldEntity = {
    ...e,
    position: toPosition(r.position),
    facingMdeg: r.facing?.angleMdeg ?? e.facingMdeg,
    moveState: MoveState.IDLE,
    speedMmS: 0,
    lifeState: LifeState.ALIVE,
    hp: Number(r.hp),
    hpMax: Number(r.hpMax),
    casting: null,
  };
  // 复活是瞬移：丢掉旧位置历史，避免从尸体位置滑过去。
  return {
    state: { ...state, entities: new Map(state.entities).set(e.id, next) },
    ops: [
      { kind: "drop", id: e.id },
      { kind: "push", id: e.id, sample: poseSample(tick, next) },
    ],
  };
}

/** atUnixMs：这批事件所在增量的服务端时刻（WorldTickUpdate.server_time_unix_ms）。 */
export function applyEvents(state: WorldState, events: readonly WorldEvent[], tick: number, atUnixMs: number): Reduced {
  return events.reduce<Reduced>(
    (acc, ev) => {
      const r = applyOne(acc.state, ev, tick, atUnixMs);
      return { state: r.state, ops: [...acc.ops, ...r.ops] };
    },
    { state, ops: [] },
  );
}

/** 按 questId 覆盖（新任务追加在后），再去掉被移除的；不改传入的数组。 */
function mergeQuests(current: readonly QuestTrack[], update: QuestTrackerUpdate): readonly QuestTrack[] {
  const gone = new Set(update.removedQuestIds);
  const upserts = new Map(update.upserts.map((q) => [q.questId, q]));
  const kept = current.filter((q) => !gone.has(q.questId)).map((q) => upserts.get(q.questId) ?? q);
  const known = new Set(current.map((q) => q.questId));
  return [...kept, ...update.upserts.filter((q) => !known.has(q.questId) && !gone.has(q.questId))];
}
