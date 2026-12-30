// 世界侧给 HUD 取数：把状态层、选中目标与自身位置整理成 HUD 的展示数据（P1-C09）。
// HUD 自己不引用状态层与协议；这里是唯一的转换点。
import { ErrorCode } from "../gen/shj/v1/errors_pb";
import {
  IDLE_LINK,
  type HudDeath,
  type HudDot,
  type HudLost,
  type HudLink,
  type HudExp,
  type HudMapShape,
  type HudRank,
  type HudSelf,
  type HudStatus,
  type HudBossBar,
  type HudTarget,
  type HudTargetKind,
  type HudView,
  type HudControl,
  type HudDanger,
  type HudSpawnArea,
  type HudZone,
  type HudGround,
  type NetLevel,
} from "../app/panels/hud/hud-types";
import { recallViewOf } from "./recall-view";
import hudConfig from "../app/panels/hud/hud-config.json";
import { EMPTY_SKILL_BAR } from "../app/panels/hud/skill-types";
import type { ConnectionState, ConnectionStatus } from "../net/connection";
import { EntityKind } from "../gen/shj/v1/common_types_pb";
import { LifeState, StatusCategory, type EffectState } from "../gen/shj/v1/world_combat_pb";
import { MonsterRank } from "../gen/shj/v1/world_pb";
import type { DeathKiller, SelfStatus, WorldEntity, WorldState } from "../state/world";
import { nextTargetId, type CycleCandidate, type CycleOptions } from "./input/cycle-target";
import { readSkillBar, type SkillUi } from "./hud-skills";
import type { BakedMap } from "./predict";
import { orderStatuses } from "./status-order";
import { controlOf } from "./control-state";
import bossBarConfig from "./boss-bar-config.json";
import { escortHudOf } from "./escort-hud";
import { interactPointsOf } from "./interact/interact-model";

/** 连接状态加往返时延分四态：在线且延迟不到阈值正常，达到阈值弱网；连接中、重连中算重连；其余断开。 */
export function netLevelOf(status: ConnectionStatus, rttMs: number | undefined, weakRttMs: number): NetLevel {
  switch (status) {
    case "online":
      return rttMs !== undefined && rttMs >= weakRttMs ? "weak" : "ok";
    case "connecting":
    case "handshaking":
    case "reconnecting":
      return "reconnecting";
    default:
      return "down";
  }
}

export interface HudNet {
  readonly level: NetLevel;
  readonly link: HudLink;
}

function lostReason(code: number | undefined): HudLost {
  if (code === ErrorCode.AUTH_SESSION_REVOKED) return "taken-over";
  if (code === ErrorCode.CHARACTER_LEASE_HELD) return "other-window";
  return "session-ended";
}

/** 连接状态 → HUD 的网络展示数据。顶号（会话被吊销）与其他会话失效分开，文案不同。 */
export function readNet(state: Pick<ConnectionState, "status" | "attempt" | "rttMs" | "errorCode" | "newBuild">, weakRttMs: number): HudNet {
  const lost = state.status === "session-lost" ? lostReason(state.errorCode) : null;
  return {
    level: netLevelOf(state.status, state.rttMs, weakRttMs),
    link: { rttMs: state.rttMs ?? null, attempt: state.attempt, lost, canRetry: state.status === "gave-up", newBuild: state.newBuild === true },
  };
}

/** 复活请求的界面状态（world/respawn.ts 维护）。 */
export interface RespawnUi {
  readonly pending: boolean;
  readonly failure: string | null;
}

export interface HudExtras {
  readonly link: HudLink;
  readonly respawn: RespawnUi;
  /** 服务端 Unix 毫秒的估计；未知为 null（倒计时按 0 算）。 */
  readonly serverUnixMs: number | null;
  /** 技能输入层的等待与失败状态（world/input/skill-input.ts）。 */
  readonly skills?: SkillUi;
  /** 与 serverUnixMs 同一时刻的本地 performance.now 毫秒；回城条把服务端时刻换成本地时刻用。不给时不显示回城条。 */
  readonly localNowMs?: number;
  /** 当前地图的复活点（烘焙地图）；服务端没下发复活点名称时，死亡画面取离自己最近的有名字的那个。 */
  readonly respawnPoints?: readonly RespawnPointRef[];
  /** 会话算好的关键提示（world/danger-prompt.ts）；不给按没有。 */
  readonly danger?: HudDanger | null;
  /** 会话算好的失控提示（带最短显示时长）；不给时按这一刻的状态现算。 */
  readonly control?: HudControl | null;
}

export interface RespawnPointRef {
  readonly xMm: number;
  readonly yMm: number;
  readonly nameKey: string | null;
}

/** 离自己最近的有名字的复活点的名称键；没有时为空串（界面写“就近复活点”）。只为显示，复活到哪由服务端定。 */
function nearestRespawnKey(s: SelfStatus, points: readonly RespawnPointRef[]): string {
  let best = "";
  let bestD = Infinity;
  for (const p of points) {
    if (p.nameKey === null) continue;
    const d = (p.xMm - s.position.xMm) ** 2 + (p.yMm - s.position.yMm) ** 2;
    if (d < bestD) [best, bestD] = [p.nameKey, d];
  }
  return best;
}

const NO_SKILL_UI: SkillUi = { pendingSkillId: null, failure: null };
const NO_EXTRAS: HudExtras = { link: IDLE_LINK, respawn: { pending: false, failure: null }, serverUnixMs: null };

const MDEG_PER_DEG = 1000;

export interface Metres {
  readonly x: number;
  readonly y: number;
  /** 本地预测的朝向（毫度）；没给时小地图用权威朝向。 */
  readonly facingMdeg?: number;
}

const MM_PER_M = 1000;
const TENTH = 10;

const toMetres = (mm: number): number => Math.round((mm / MM_PER_M) * TENTH) / TENTH;
const round1 = (m: number): number => Math.round(m * TENTH) / TENTH;

/** 同一状态可能有多份（不同来源分开保留，如区域减速与技能减速）：图标按状态只显示一个，层数取最大。 */
/** 有害的状态分类（P2-S07g，status.category）：控制、定身、击退、行为限制、减速、禁疗、持续伤害、印记、属性减益。 */
const HARMFUL: ReadonlySet<StatusCategory> = new Set([
  StatusCategory.HARD_CC,
  StatusCategory.ROOT,
  StatusCategory.KNOCKBACK,
  StatusCategory.BEHAVIOR_LIMIT,
  StatusCategory.SLOW,
  StatusCategory.ANTI_HEAL,
  StatusCategory.DOT,
  StatusCategory.MARK,
  StatusCategory.STAT_DEBUFF,
]);

type StatusTimer = NonNullable<HudStatus["timer"]>;

/** 一份效果的剩余时间；无时限（到期为 0）或服务端时刻未知为 null。 */
function timerOf(e: EffectState, serverUnixMs: number | null): StatusTimer | null {
  const expires = Number(e.expiresAtUnixMs);
  if (expires === 0 || e.durationMs === 0 || serverUnixMs === null) return null;
  const left = Math.max(0, expires - serverUnixMs);
  return { remainingS: Math.ceil(left / MS_PER_S), fraction: Math.min(1, left / e.durationMs) };
}

interface MergedStatus {
  readonly stacks: number;
  readonly harmful: boolean;
  readonly category: StatusCategory;
  /** 剩余最久的一份；有一份无时限就是 "forever"。 */
  readonly timer: StatusTimer | "forever";
  readonly mine: boolean;
}

function mergeStatus(prev: MergedStatus | undefined, e: EffectState, serverUnixMs: number | null, selfId: bigint | null): MergedStatus {
  const own = timerOf(e, serverUnixMs) ?? "forever";
  const timer = prev === undefined ? own : prev.timer === "forever" || own === "forever" ? "forever" : own.remainingS > prev.timer.remainingS ? own : prev.timer;
  return {
    stacks: Math.max(prev?.stacks ?? 0, e.stacks),
    harmful: (prev?.harmful ?? false) || HARMFUL.has(e.category),
    category: prev?.category !== undefined && prev.category !== StatusCategory.UNSPECIFIED ? prev.category : e.category,
    timer,
    mine: (prev?.mine ?? false) || (selfId !== null && selfId !== 0n && e.sourceEntityId === selfId),
  };
}

/** selfId：给了就标出自己施加的（只用于目标身上的状态）。 */
function statusesOf(effects: readonly EffectState[], serverUnixMs: number | null, selfId: bigint | null = null): readonly HudStatus[] {
  const byId = new Map<string, MergedStatus>();
  for (const e of effects) byId.set(e.statusId, mergeStatus(byId.get(e.statusId), e, serverUnixMs, selfId));
  return orderStatuses(
    [...byId].map(([statusId, v]) => ({
      statusId,
      stacks: v.stacks,
      ...(v.harmful ? { harmful: true } : {}),
      ...(v.category !== StatusCategory.UNSPECIFIED ? { category: v.category } : {}),
      ...(v.timer !== "forever" ? { timer: v.timer } : {}),
      ...(v.mine ? { mine: true } : {}),
    })),
  );
}

/** 战斗中的剩余秒数：服务端时刻未知时按 0 算剩余（只显示“战斗中”）。 */
function combatOf(s: SelfStatus, serverUnixMs: number | null): { combat?: { readonly leavesInS: number } } {
  if (!s.inCombat) return {};
  const left = serverUnixMs === null ? 0 : Math.max(0, Math.ceil((s.leavesCombatAtUnixMs - serverUnixMs) / 1000));
  return { combat: { leavesInS: left } };
}

function selfOf(s: SelfStatus, serverUnixMs: number | null = null): HudSelf {
  return {
    name: s.name,
    classId: s.classId,
    realmNode: s.realmNode,
    hp: s.hp,
    hpMax: s.hpMax,
    mp: s.mp,
    mpMax: s.mpMax,
    shield: s.shieldTotal,
    alive: s.lifeState === LifeState.ALIVE,
    inSafeZone: s.inSafeZone,
    statuses: statusesOf(s.effects, serverUnixMs),
    ...combatOf(s, serverUnixMs),
  };
}

function kindOf(kind: EntityKind): HudTargetKind | null {
  switch (kind) {
    case EntityKind.PLAYER:
      return "player";
    case EntityKind.MONSTER:
      return "monster";
    case EntityKind.DUMMY:
      return "dummy";
    default:
      return null;
  }
}

const RANKS: Readonly<Partial<Record<MonsterRank, HudRank>>> = {
  [MonsterRank.NORMAL_MELEE]: "normal",
  [MonsterRank.NORMAL_RANGED]: "normal",
  [MonsterRank.NORMAL_HEAVY]: "normal",
  [MonsterRank.RARE]: "rare",
  [MonsterRank.ELITE]: "elite",
  [MonsterRank.CAVE_BOSS]: "cave_boss",
  [MonsterRank.REGION_BOSS]: "region_boss",
  [MonsterRank.TEAM_BOSS]: "team_boss",
};

/** 服务端下发的怪物层级 → 目标框层级；只有怪物有层级。 */
function rankOf(e: WorldEntity): HudRank | null {
  return e.kind === EntityKind.MONSTER ? (RANKS[e.rank] ?? null) : null;
}

const BOSS_RANKS: ReadonlySet<MonsterRank> = new Set([MonsterRank.CAVE_BOSS, MonsterRank.REGION_BOSS, MonsterRank.TEAM_BOSS]);

/** 首领条的显示范围（米，表现参数，boss-bar-config.json）。 */
export const BOSS_BAR_RANGE_M: number = bossBarConfig.rangeM;

/** 首领战斗中：服务端的怪物战斗中标记（S07g，进入追击即置上，回位或死亡清掉）。 */
const bossEngaged = (e: WorldEntity): boolean =>
  e.kind === EntityKind.MONSTER && BOSS_RANKS.has(e.rank) && e.lifeState === LifeState.ALIVE && e.inCombat;

function bossBarView(e: WorldEntity, state: WorldState): HudBossBar {
  const c = state.contribution;
  const staged = e.phaseThresholdsBps.length > 0 && e.phaseIndex > 0;
  return {
    id: e.id.toString(),
    name: e.name,
    templateId: e.templateId,
    hp: e.hp,
    hpMax: e.hpMax,
    boss: {
      phaseIndex: staged ? e.phaseIndex : null,
      phaseCount: staged ? e.phaseThresholdsBps.length + 1 : null,
      thresholdsBps: e.phaseThresholdsBps,
      castingSkillId: e.casting?.skillId ?? null,
      contribution: c !== null && c.monsterEntityId === e.id ? { bps: c.contributionBps, thresholdBps: c.thresholdBps, eligible: c.eligible } : null,
    },
  };
}

/** 首领条：不跟选中目标走。战斗中的首领里，优先本人有贡献的；否则取显示范围内最近的。 */
function bossBarOf(state: WorldState, self: Metres): HudBossBar | null {
  let best: { readonly e: WorldEntity; readonly d: number } | null = null;
  for (const e of state.entities.values()) {
    if (!bossEngaged(e)) continue;
    if (state.contribution?.monsterEntityId === e.id) return bossBarView(e, state);
    const d = Math.hypot(e.position.xMm / MM_PER_M - self.x, e.position.yMm / MM_PER_M - self.y);
    if (d <= BOSS_BAR_RANGE_M && (best === null || d < best.d)) best = { e, d };
  }
  return best === null ? null : bossBarView(best.e, state);
}

function targetOf(e: WorldEntity, self: Metres, serverUnixMs: number | null, selfId: bigint): HudTarget | null {
  const kind = kindOf(e.kind);
  if (kind === null || e.lifeState !== LifeState.ALIVE) return null;
  return {
    id: e.id.toString(),
    kind,
    name: e.name,
    templateId: e.templateId,
    artId: e.artId,
    classId: e.classId,
    hp: e.hp,
    hpMax: e.hpMax,
    shield: e.shieldTotal,
    distanceM: round1(Math.hypot(e.position.xMm / MM_PER_M - self.x, e.position.yMm / MM_PER_M - self.y)),
    statuses: statusesOf(e.effects, serverUnixMs, selfId),
    rank: rankOf(e),
    affixNameKey: e.affixNameKey,
    returning: e.returning,
  };
}

function dotsOf(entities: ReadonlyMap<bigint, WorldEntity>): readonly HudDot[] {
  const dots: HudDot[] = [];
  for (const e of entities.values()) {
    if (e.lifeState !== LifeState.ALIVE) continue;
    const kind = kindOf(e.kind);
    if (kind === null) continue;
    dots.push({ x: toMetres(e.position.xMm), y: toMetres(e.position.yMm), kind: kind === "player" ? "player" : "monster" });
  }
  return dots;
}

const MS_PER_S = 1000;

/** 击杀者换成目标框同一套叫法；不是玩家、怪物、木桩的（不该出现）当作不知道。 */
function killerView(k: DeathKiller | null): HudDeath["killer"] {
  const kind = k === null ? null : kindOf(k.kind);
  return k === null || kind === null ? null : { kind, name: k.name, templateId: k.templateId };
}

/** 倒下后的复活界面数据：倒计时与放行都取服务端下发的时刻和状态，客户端不套任何复活规则。 */
function deathOf(s: SelfStatus, ext: HudExtras): HudDeath | null {
  if (s.lifeState === LifeState.ALIVE) return null;
  const left = ext.serverUnixMs === null || s.respawnableAtUnixMs === 0 ? 0 : Math.max(0, s.respawnableAtUnixMs - ext.serverUnixMs);
  const remainingSec = Math.ceil(left / MS_PER_S);
  return {
    remainingSec,
    canRespawn: s.lifeState === LifeState.RESPAWNABLE && remainingSec === 0,
    pending: ext.respawn.pending,
    failure: ext.respawn.failure,
    pointNameKey: s.respawnPointNameKey !== "" ? s.respawnPointNameKey : nearestRespawnKey(s, ext.respawnPoints ?? []),
    killer: killerView(s.killer),
  };
}

export function readHudView(state: WorldState, selected: bigint | null, self: Metres, net: NetLevel, ext: HudExtras = NO_EXTRAS): HudView {
  const selfPos = { x: round1(self.x), y: round1(self.y) };
  if (state.self === null) {
    return { phase: net === "down" ? "error" : "loading", self: null, target: null, net, selfPos, selfFacingMdeg: 0, dots: [], canCycle: false, link: ext.link, death: null, skillBar: EMPTY_SKILL_BAR, mapId: state.mapId, exp: null };
  }
  const picked = selected === null ? undefined : state.entities.get(selected);
  const me = selfOf(state.self, ext.serverUnixMs);
  // 朝向按整度取整：小地图箭头够用，也免得每帧细微变化都让 HUD 重绘。
  const death = deathOf(state.self, ext);
  const selfFacingMdeg = Math.round((self.facingMdeg ?? state.self.facingMdeg) / MDEG_PER_DEG) * MDEG_PER_DEG;
  return {
    phase: "ready",
    self: me,
    target: picked ? targetOf(picked, self, ext.serverUnixMs, state.self.entityId) : null,
    bossBar: bossBarOf(state, self),
    escort: escortHudOf(state.escort, ext.serverUnixMs),
    net,
    selfPos,
    selfFacingMdeg,
    dots: dotsOf(state.entities),
    questPoints: interactPointsOf(state.self?.quests ?? [], state.mapId).map((p) => ({ x: p.xMm / MM_PER_M, y: p.yMm / MM_PER_M })),
    canCycle: me.alive && cycleCandidates(state).length > 0,
    link: ext.link,
    death,
    danger: death === null ? (ext.danger ?? null) : null,
    control: me.alive ? (ext.control !== undefined ? ext.control : controlOf(state.self.effects, ext.serverUnixMs)) : null,
    skillBar: readSkillBar(state, { selected, self, serverUnixMs: ext.serverUnixMs, ui: ext.skills ?? NO_SKILL_UI }),
    mapId: state.mapId,
    exp: expOf(state.self),
    recall: ext.serverUnixMs === null || ext.localNowMs === undefined ? null : recallViewOf(state.self, { serverNowMs: ext.serverUnixMs, localNowMs: ext.localNowMs }),
  };
}

/** 目标切换的候选：视野内活着的怪物和木桩（玩家点选，不参与轮换）。 */
export function cycleCandidates(state: WorldState): readonly CycleCandidate[] {
  const out: CycleCandidate[] = [];
  for (const e of state.entities.values()) {
    if (e.lifeState !== LifeState.ALIVE) continue;
    if (e.kind === EntityKind.MONSTER || e.kind === EntityKind.DUMMY) out.push({ id: e.id, position: e.position });
  }
  return out;
}

/** 目标切换按钮：下一个要选的实体（离自己由近到远轮换）；没有可选目标返回 null。 */
export function pickCycleTarget(state: WorldState, self: Metres, selected: bigint | null, opts: CycleOptions = {}): bigint | null {
  return nextTargetId(cycleCandidates(state), { xMm: self.x * MM_PER_M, yMm: self.y * MM_PER_M }, selected, opts);
}

/** showDevOnly：开发构建才标出只在 dev/test 加载的练功点（正式环境那里不刷怪）。 */
export function mapShapeOf(bake: BakedMap, showDevOnly: boolean): HudMapShape {
  const zones: HudZone[] = bake.safeZones.map(({ shape }) =>
    shape.kind === "circle"
      ? { kind: "circle", x: shape.xMm / MM_PER_M, y: shape.yMm / MM_PER_M, r: shape.radiusMm / MM_PER_M }
      : { kind: "polygon", points: shape.pointsMm.map(([x, y]) => [x / MM_PER_M, y / MM_PER_M] as const) },
  );
  const spawnAreas: HudSpawnArea[] = bake.spawnCircles.flatMap(({ shape, devOnly }) =>
    shape.kind === "circle" && (showDevOnly || !devOnly) && shape.radiusMm / MM_PER_M >= hudConfig.minimapMinSpawnRadiusM ? [{ x: shape.xMm / MM_PER_M, y: shape.yMm / MM_PER_M, r: shape.radiusMm / MM_PER_M }] : [],
  );
  return { widthM: bake.widthMm / MM_PER_M, heightM: bake.heightMm / MM_PER_M, safeZones: zones, spawnAreas, ground: groundOf(bake.ground), blockers: blockersOf(bake.blockers) };
}

const toPoint = ([x, y]: readonly [number, number]): readonly [number, number] => [x / MM_PER_M, y / MM_PER_M];

/** 地表材质层换成米（小地图底图，与世界地面同一份烘焙数据）。 */
function groundOf(g: BakedMap["ground"]): HudGround {
  return {
    defaultMaterial: g.defaultMaterial,
    areas: g.areas.map((a) => ({ material: a.material, points: a.pointsMm.map(toPoint) })),
    paths: g.paths.map((p) => ({ material: p.material, points: p.pointsMm.map(toPoint), width: p.widthMm / MM_PER_M })),
  };
}

/** 阻挡边首尾相接成逆时针多边形：取每条边的起点（米）。 */
function blockersOf(blockers: BakedMap["blockers"]): HudMapShape["blockers"] {
  return blockers.map((b) => b.edges.map(([x, y]) => [x / MM_PER_M, y / MM_PER_M] as const));
}

/** 修为条：服务端的当前修为与门槛；最近一次境界提升的 tick 让条闪一下。 */
function expOf(self: NonNullable<WorldState["self"]>): HudExp | null {
  const c = self.cultivation;
  if (c === null) return null;
  const base = { current: c.current, required: c.required, full: c.full };
  return self.lastNodeUp === null ? base : { ...base, nodeUpTick: Number(self.lastNodeUp.tick) };
}
