// 协议消息 → 状态层数据。只做字段搬运与类型收窄（bigint → number），不做任何玩法计算。
import type { EscortStateChanged, TutorialStepUpdate } from "../../gen/shj/v1/world_progress_pb";
import type { EntityMove } from "../../gen/shj/v1/world_pb";
import type { EntityAppearance, ManualSwitchState, SelfState, WorldSnapshot } from "../../gen/shj/v1/world_pb";
import { LifeState } from "../../gen/shj/v1/world_combat_pb";
import { EntityKind } from "../../gen/shj/v1/common_types_pb";
import { EntityFlag, MoveState } from "../../gen/shj/v1/world_pb";
import type { PoseSample } from "./interpolation";
import { mapViewOf } from "./map-view";
import type { CultivationProgress, EscortView, ManualSwitchView, PositionMm, RegionBossWindowView, SelfStatus, WorldEntity, WorldState } from "./types";

/** 功法切换状态：没下发为 null（不当作免费）。 */
export function manualSwitchOf(m: ManualSwitchState | undefined): ManualSwitchView | null {
  if (m === undefined) return null;
  return { readyAtUnixMs: Number(m.readyAtUnixMs), nextCost: Number(m.nextCost), nextFree: m.nextFree, currencyId: m.currencyId, unlockNode: m.unlockNode };
}
import type { RegionBossWindow } from "../../gen/shj/v1/world_loot_pb";
import type { CultivationState } from "../../gen/shj/v1/world_progress_pb";

const ORIGIN: PositionMm = { xMm: 0, yMm: 0 };

export const toPosition = (v: { xMm: number; yMm: number } | undefined): PositionMm =>
  v ? { xMm: v.xMm, yMm: v.yMm } : ORIGIN;

export function entityFromAppearance(a: EntityAppearance): WorldEntity | null {
  if (!a.ref || a.ref.entityId === 0n) return null;
  return {
    id: a.ref.entityId,
    kind: a.ref.kind ?? EntityKind.UNSPECIFIED,
    characterId: a.characterId,
    name: a.name,
    classId: a.classId,
    templateId: a.templateId,
    artId: a.artId,
    npcId: a.npcId,
    appearancePresetId: a.appearancePresetId,
    realmNode: a.realmNode,
    position: toPosition(a.move?.position),
    facingMdeg: a.move?.facing?.angleMdeg ?? 0,
    moveState: a.move?.state ?? MoveState.IDLE,
    speedMmS: a.move?.speedMmS ?? 0,
    lifeState: a.lifeState,
    hp: Number(a.hp),
    hpMax: Number(a.hpMax),
    shieldTotal: Number(a.shieldTotal),
    effects: a.effects,
    casting: a.casting ?? null,
    inSafeZone: a.inSafeZone || a.flags.includes(EntityFlag.IN_SAFE_ZONE),
    returning: a.flags.includes(EntityFlag.RETURNING),
    inCombat: a.flags.includes(EntityFlag.IN_COMBAT),
    escort: a.flags.includes(EntityFlag.ESCORT),
    phaseThresholdsBps: a.phaseThresholdsBps,
    phaseIndex: a.phaseIndex,
    rank: a.rank,
    affixId: a.affixId,
    affixNameKey: a.affixNameKey,
    stance: a.stance,
    landmarkId: a.landmarkId,
    landmarkNameKey: a.landmarkNameKey,
    waystoneActive: a.waystoneActive,
  };
}

export function poseSample(tick: number, e: Pick<WorldEntity, "position" | "facingMdeg" | "moveState" | "speedMmS">): PoseSample {
  return { tick, position: e.position, facingMdeg: e.facingMdeg, moveState: e.moveState, speedMmS: e.speedMmS };
}

export function moveToEntityPatch(m: EntityMove): Pick<WorldEntity, "position" | "facingMdeg" | "moveState" | "speedMmS"> {
  return {
    position: toPosition(m.position),
    facingMdeg: m.facing?.angleMdeg ?? 0,
    moveState: m.state,
    speedMmS: m.speedMmS,
  };
}

/** 教学：没有或不带步骤都按没有教学。 */
export const tutorialOf = (t: TutorialStepUpdate | undefined): TutorialStepUpdate | null => (t?.step === undefined ? null : t);

export function selfFromProto(s: SelfState): SelfStatus {
  return {
    entityId: s.entityId,
    characterId: s.characterId,
    name: s.name,
    classId: s.classId,
    manualId: s.manualId,
    realmNode: s.realmNode,
    position: toPosition(s.position),
    facingMdeg: s.facing?.angleMdeg ?? 0,
    lifeState: s.lifeState === LifeState.UNSPECIFIED ? LifeState.ALIVE : s.lifeState,
    respawnableAtUnixMs: Number(s.respawnableAtUnixMs),
    hp: Number(s.hp),
    hpMax: Number(s.hpMax),
    mp: Number(s.mp),
    mpMax: Number(s.mpMax),
    shieldTotal: Number(s.shieldTotal),
    resources: new Map(s.resources.map((r) => [r.resourceId, { value: Number(r.value), max: Number(r.max) }])),
    stats: new Map(s.stats.map((e) => [e.statId, Number(e.value)])),
    effectiveMoveSpeedMmS: Number(s.effectiveMoveSpeedMmS),
    panelVersion: Number(s.panelVersion),
    cooldowns: new Map(s.cooldowns.map((c) => [c.skillId, { readyAtUnixMs: Number(c.readyAtUnixMs), totalMs: c.totalMs }])),
    recastWindows: new Map(s.recastWindows.filter((w) => w.expiresAtUnixMs > 0n).map((w) => [w.skillId, Number(w.expiresAtUnixMs)])),
    equippedSkillIds: s.equippedSkillIds,
    basicAttackSkillId: s.basicAttackSkillId,
    unlockedSkillIds: s.unlockedSkillIds,
    manualSwitch: manualSwitchOf(s.manualSwitch),
    manuals: s.manuals,
    slotUnlockNodes: s.slotUnlockNodes,
    effects: s.effects,
    casting: s.casting ?? null,
    inCombat: s.inCombat,
    leavesCombatAtUnixMs: Number(s.leavesCombatAtUnixMs),
    inSafeZone: s.inSafeZone,
    lastCorrection: null,
    skills: new Map(s.skills.map((d) => [d.skillId, d])),
    moveLocks: s.moveLocks,
    respawnPointNameKey: s.respawnPointNameKey,
    // 快照不带击杀者（断线重连后死亡画面只少这一行）。
    killer: null,
    cultivation: s.cultivation === undefined ? null : cultivationOf(s.cultivation),
    lastNodeUp: null,
    quests: s.quests,
    channel: s.channel ?? null,
    recallReadyAtUnixMs: Number(s.recallReadyAtUnixMs),
    lastChannelEnd: null,
    tutorial: tutorialOf(s.tutorial),
  };
}

/** 初始快照 → 完整世界状态（整表替换，不保留任何旧内容）。 */
export function stateFromSnapshot(snap: WorldSnapshot, tick: number): WorldState {
  const entities = new Map<bigint, WorldEntity>();
  const selfId = snap.self?.entityId;
  for (const a of snap.visible) {
    const e = entityFromAppearance(a);
    if (e && e.id !== selfId) entities.set(e.id, e);
  }
  return {
    phase: "ready",
    mapId: snap.mapId,
    discoveredMapIds: snap.discoveredMapIds,
    mapInstanceId: snap.mapInstanceId,
    mapContentHash: snap.mapContentHash,
    snapshotReason: snap.reason,
    tickHz: snap.tickHz,
    serverTick: tick,
    movesTruncated: false,
    entities,
    self: snap.self ? selfFromProto(snap.self) : null,
    corpses: new Map(),
    groundDrops: new Map(snap.groundDrops.map((d) => [d.dropId, d])),
    groundWarnings: new Map(),
    pickupRangeMm: snap.pickupRangeMm,
    lastDropRemoved: null,
    bossPhases: new Map(),
    contribution: null,
    regionBossWindows: new Map(snap.regionBossWindows.map((w) => [w.poolId, regionBossWindowOf(w)])),
    groundAreas: new Map(snap.groundAreas.map((a) => [a.areaId, a])),
    escort: null,
    mapView: mapViewOf(snap.mapView),
  };
}

/** 护送状态：时间换成数字毫秒（P2-A18 EscortStateChanged，整条替换）。 */
export function escortOf(v: EscortStateChanged, atUnixMs: number): EscortView {
  const { escortEntityId, escortId, mechanicEventId, state, endReason, checkpointsReached, checkpointCount } = v;
  return { escortEntityId, escortId, mechanicEventId, state, abandonAtUnixMs: Number(v.abandonAtUnixMs), endReason, checkpointsReached, checkpointCount, atUnixMs };
}

/** 妖王刷新窗口：时间换成数字毫秒（快照与 RegionBossWindow 事件共用）。 */
export function regionBossWindowOf(w: RegionBossWindow): RegionBossWindowView {
  return { poolId: w.poolId, monsterTemplateId: w.monsterTemplateId, nameKey: w.nameKey, state: w.state, opensAtUnixMs: Number(w.opensAtUnixMs), closesAtUnixMs: Number(w.closesAtUnixMs) };
}

/** 修为状态整体替换（快照、CultivationChanged、RealmNodeChanged 共用）。 */
export function cultivationOf(c: CultivationState): CultivationProgress {
  return { current: Number(c.cultivation), required: Number(c.cultivationRequired), breakthroughReady: c.breakthroughReady, nodeNameKey: c.nodeNameKey, breakthroughEnabled: c.breakthroughEnabled, nextUnlockIds: [...c.nextUnlockIds], full: c.cultivationFull, nextNode: c.nextNode };
}
