// 只读调试对象（P1-C14）：e2e 断言读实体表、自身、连接状态与死亡 tick，不比截图。
// 只在开发与 devhost 构建里由世界页挂到 window.__shjDebug；正式构建不打包（与调试面板同一开关）。
import { EntityKind } from "../gen/shj/v1/common_types_pb";
import { LifeState, ShapeKind, type CastStarted } from "../gen/shj/v1/world_combat_pb";
import { CorrectionReason } from "../gen/shj/v1/world_pb";
import type { TutorialStepUpdate } from "../gen/shj/v1/world_progress_pb";
import type { CastActionEntry } from "./scene/cast-action-log";

const MM_PER_M = 1000;

interface Pos {
  readonly xMm: number;
  readonly yMm: number;
}

export interface ProbeSelf {
  readonly entityId: bigint;
  readonly name: string;
  readonly position: Pos;
  readonly hp: number;
  readonly hpMax: number;
  readonly lifeState: LifeState;
  /** 当前教学（SelfState.tutorial 与 TutorialStepUpdate），没有时为 null 或不填。 */
  readonly tutorial?: TutorialStepUpdate | null;
  /** 属性原值（AttributesSync，键为服务端 StatID）；不填为空。 */
  readonly stats?: ReadonlyMap<string, number>;
}

/** 教学当前一步（e2e 用新号自己走完教学用）：世界标记坐标为米。 */
export interface ProbeTutorialView {
  readonly stepId: string;
  readonly index: number;
  readonly total: number;
  readonly markers: readonly { readonly id: string; readonly x: number; readonly y: number }[];
}

export interface ProbeEntity {
  readonly id: bigint;
  readonly kind: EntityKind;
  readonly name: string;
  readonly templateId: string;
  readonly position: Pos;
  readonly hp: number;
  readonly hpMax: number;
  readonly lifeState: LifeState;
  /** 正在施法（带预警形状）；状态层实体有这一项，测试替身可以不给。 */
  readonly casting?: CastStarted | null;
}

/** 一次进行中的施法（P2-C16 第 13 步躲重击用）：形状换成米与度。 */
export interface ProbeCastView {
  readonly casterId: string;
  readonly templateId: string;
  readonly skillId: string;
  /** 出招动作名（CastStarted.anim），空串为默认 attack。 */
  readonly anim: string;
  readonly heavy: boolean;
  readonly windupMs: number;
  readonly windupRemainingMs: number;
  readonly commitAtUnixMs: number;
  readonly shape: {
    readonly kind: string;
    readonly x: number;
    readonly y: number;
    readonly facingDeg: number;
    readonly radiusM: number;
    readonly lengthM: number;
    readonly widthM: number;
    readonly angleDeg: number;
  } | null;
}

export interface ProbeCorrection {
  readonly tick: number;
  readonly reason: CorrectionReason;
  readonly errorMm: number;
  readonly action: "snap" | "smooth";
  /** 诊断读数（2026-12-18 贴墙 BLOCKED 排查）：纠正给的权威位置、朝向、最后确认序号与本地收到时刻。 */
  readonly lastAcceptedSeq?: number;
  readonly position?: { readonly xMm: number; readonly yMm: number };
  readonly facingMdeg?: number;
  readonly atMs?: number;
}

/** 一次发出的移动消息与当时的本地预测（预测器的 SendRecord，原样给出）。 */
export interface ProbeSend {
  readonly atMs: number;
  readonly seq: number;
  readonly kind: string;
  readonly reported: { readonly xMm: number; readonly yMm: number };
  readonly angleMdeg?: number;
  readonly facingMdeg?: number;
  readonly posUm: { readonly x: number; readonly y: number };
  readonly leg: { readonly startMm: { readonly x: number; readonly y: number }; readonly angleMdeg: number; readonly distUm: number } | null;
}

export interface ProbeSource {
  readonly self: () => ProbeSelf | null;
  readonly entities: () => ReadonlyMap<bigint, ProbeEntity>;
  readonly net: () => string;
  /** 本人位置纠正记录（预测器）；没有预测器时不给。 */
  readonly corrections?: () => readonly ProbeCorrection[];
  /** 最近发出的移动消息；没有预测器时不给。 */
  readonly sends?: () => readonly ProbeSend[];
  /** 本地预测的实时位置（米，画面上的位置）；没有自身时为 null。 */
  readonly predicted?: () => { readonly x: number; readonly y: number } | null;
  /** 出招时精灵实际播的动作（scene/cast-action-log）。 */
  readonly castActions?: () => readonly CastActionEntry[];
  /** 头顶表现排查（E01）：本人身上的状态、此刻服务端时间、画着的灵光环与霸体光晕。 */
  readonly overlays?: () => ProbeOverlays;
  /** 世界坐标（米，地面高度）换成页面坐标（像素）：e2e 点 NPC、点怪用。 */
  readonly screenAt?: (x: number, y: number) => { readonly x: number; readonly y: number };
}

export interface ProbeOverlays {
  readonly effects: readonly { readonly statusId: string; readonly category: number; readonly expiresAtUnixMs: number }[];
  readonly serverNowMs: number;
  readonly stun: readonly string[];
  readonly armor: readonly string[];
  readonly bounds: readonly string[];
}

export interface ProbeCorrectionView {
  readonly tick: number;
  /** 原因名（BUDGET、JUMP、BLOCKED、OUT_OF_BOUNDS、LAG、DRIFT）。 */
  readonly reason: string;
  readonly errorM: number;
  readonly action: "snap" | "smooth";
  /** 纠正给的权威位置（米）、朝向、最后确认序号、本地收到时刻（毫秒）；预测器没给时缺省。 */
  readonly x?: number;
  readonly y?: number;
  readonly facingMdeg?: number;
  readonly lastAcceptedSeq?: number;
  readonly t?: number;
}

export interface ProbeSelfView {
  readonly id: string;
  readonly name: string;
  readonly x: number;
  readonly y: number;
  readonly hp: number;
  readonly hpMax: number;
  readonly alive: boolean;
}

export interface ProbeEntityView {
  readonly id: string;
  readonly kind: "player" | "monster" | "other";
  readonly name: string;
  readonly templateId: string;
  readonly x: number;
  readonly y: number;
  readonly hp: number;
  readonly hpMax: number;
  readonly alive: boolean;
}

/** 一次伤害结算（DamageDealt 里调试要用的几项）。 */
export interface ProbeEffect {
  readonly tick: number;
  readonly targetId: bigint;
  readonly statusId: string;
  readonly sourceSkillId: string;
  readonly expiresAtUnixMs: number;
}

export interface ProbeEffectView {
  readonly tick: number;
  readonly statusId: string;
  readonly sourceSkillId: string;
  readonly expiresAtUnixMs: number;
}

export interface ProbeHit {
  readonly tick: number;
  readonly sourceId: bigint;
  readonly targetId: bigint;
  readonly hpDamage: number;
  readonly lethal: boolean;
  /** 技能、效果、伤害类型（DamageDealt 原样；持续区域的跳伤 damage_type 为 PERSISTENT）；旧调用方可以不给。 */
  readonly skillId?: string;
  readonly effectId?: string;
  readonly damageType?: string;
}

/** 本人受到的一次伤害：来源不在视野时种类与坐标为 null。 */
export interface ProbeHitView {
  readonly tick: number;
  readonly sourceId: string;
  readonly sourceKind: ProbeEntityView["kind"] | null;
  readonly templateId: string | null;
  readonly sourceX: number | null;
  readonly sourceY: number | null;
  readonly selfX: number;
  readonly selfY: number;
  readonly hpDamage: number;
  readonly lethal: boolean;
  readonly skillId: string;
  readonly effectId: string;
  readonly damageType: string;
}

/** 只留最近这么多条本人受伤记录。 */
const HIT_LOG_SIZE = 20;

/** 一条资源同步（ResourceSync 里调试要用的几项）。 */
export interface ProbeResource {
  readonly tick: number;
  readonly entityId: bigint;
  readonly hp: number;
  readonly mp: number;
  readonly mpMax: number;
}

export interface ProbeResourceView {
  readonly tick: number;
  readonly hp: number;
  readonly mp: number;
  readonly mpMax: number;
}

/** 只留最近这么多条本人资源同步。 */
const RESOURCE_LOG_SIZE = 30;

export interface DebugProbe {
  self(): ProbeSelfView | null;
  /** 自己的属性原值，键为服务端 StatID（P2-C04 穿戴前后对照对比预告）。 */
  stats(): Readonly<Record<string, number>>;
  entities(): readonly ProbeEntityView[];
  /** 正在施法的实体与预警形状（画在画布上，DOM 读不到）。 */
  casts(): readonly ProbeCastView[];
  /** 出招时精灵想播与实际播的动作（换图集验收用，总指挥 2026-12-31）。 */
  castActions(): readonly CastActionEntry[];
  net(): string;
  /** 收到 EntityDied 时由世界会话调用：记下实体与服务端 tick。 */
  recordDeath(id: bigint, tick: number): void;
  deaths(): readonly { readonly id: string; readonly tick: number }[];
  /** 本人位置纠正（第 6 步“被拉回”定位用）。 */
  corrections(): readonly ProbeCorrectionView[];
  /** 最近发出的移动消息（贴墙排查用）。 */
  sends(): readonly ProbeSend[];
  /** 收到 DamageDealt 时由世界会话调用；只记目标是本人的，记下当时来源与本人的坐标。 */
  recordHit(hit: ProbeHit): void;
  /** 记一条挂上的状态（EffectApplied）；只留挂到自己身上的。 */
  recordEffect(fx: ProbeEffect): void;
  /** 挂到自己身上的状态，最近 HIT_LOG_SIZE 条（P2-C16 第 13 步分清“没打中”还是“提示没显示”）。 */
  effectsTaken(): readonly ProbeEffectView[];
  /** 本人最近受到的伤害（第 13 步查谁打死的）。 */
  hitsTaken(): readonly ProbeHitView[];
  /** 本地预测的实时位置（米）：调试面板 250 毫秒才刷新一次坐标，量停步、滑动要读这个。 */
  predicted(): { readonly x: number; readonly y: number } | null;
  /** 收到 ResourceSync 时由世界会话调用；只记本人的。 */
  recordResource(r: ProbeResource): void;
  /** 本人最近收到的资源同步（第 11 步灵力不涨时交给后端）。 */
  resourceSyncs(): readonly ProbeResourceView[];
  overlays(): ProbeOverlays | null;
  /** 当前教学的一步与世界标记；没有教学时为 null。 */
  tutorial(): ProbeTutorialView | null;
  /** 世界坐标（米）在页面上的位置（像素）；会话没给换算时为 null。 */
  screenAt(x: number, y: number): { readonly x: number; readonly y: number } | null;
}

function tutorialView(update: TutorialStepUpdate | null | undefined): ProbeTutorialView | null {
  const step = update?.step;
  if (step === undefined) return null;
  const markers = step.highlights.flatMap((h) => {
    if (h.target.case !== "world") return [];
    const p = h.target.value.position;
    return [{ id: h.target.value.markerId, x: (p?.xMm ?? 0) / MM_PER_M, y: (p?.yMm ?? 0) / MM_PER_M }];
  });
  return { stepId: step.stepId, index: step.index, total: step.total, markers };
}

const kindOf = (k: EntityKind): ProbeEntityView["kind"] => (k === EntityKind.PLAYER ? "player" : k === EntityKind.MONSTER ? "monster" : "other");

function hitView(src: ProbeSource, hit: ProbeHit, self: ProbeSelf): ProbeHitView {
  const from = src.entities().get(hit.sourceId);
  // 自身位置优先取本地预测：服务端快照里的自身位置只在纠正时更新（2026-12-31 实跑一直停在传送点）。
  const here = src.predicted?.() ?? null;
  return {
    tick: hit.tick,
    sourceId: String(hit.sourceId),
    sourceKind: from === undefined ? null : kindOf(from.kind),
    templateId: from === undefined ? null : from.templateId,
    sourceX: from === undefined ? null : from.position.xMm / MM_PER_M,
    sourceY: from === undefined ? null : from.position.yMm / MM_PER_M,
    selfX: here?.x ?? self.position.xMm / MM_PER_M,
    selfY: here?.y ?? self.position.yMm / MM_PER_M,
    hpDamage: hit.hpDamage,
    lethal: hit.lethal,
    skillId: hit.skillId ?? "",
    effectId: hit.effectId ?? "",
    damageType: hit.damageType ?? "",
  };
}

const MDEG_PER_DEG = 1000;

function castView(e: ProbeEntity, c: CastStarted): ProbeCastView {
  const w = c.warning;
  return {
    casterId: String(e.id),
    templateId: e.templateId,
    skillId: c.skillId,
    anim: c.anim,
    heavy: c.heavy,
    windupMs: c.windupMs,
    windupRemainingMs: c.windupRemainingMs,
    commitAtUnixMs: Number(c.commitAtUnixMs),
    shape:
      w === undefined
        ? null
        : {
            kind: (ShapeKind[w.kind] ?? String(w.kind)).replace(/^SHAPE_KIND_/u, ""),
            x: (w.origin?.xMm ?? 0) / MM_PER_M,
            y: (w.origin?.yMm ?? 0) / MM_PER_M,
            facingDeg: (w.facing?.angleMdeg ?? 0) / MDEG_PER_DEG,
            radiusM: w.radiusMm / MM_PER_M,
            lengthM: w.lengthMm / MM_PER_M,
            widthM: w.widthMm / MM_PER_M,
            angleDeg: w.angleMdeg / MDEG_PER_DEG,
          },
  };
}

export function createDebugProbe(src: ProbeSource): DebugProbe {
  const deaths: { id: string; tick: number }[] = [];
  let hits: readonly ProbeHitView[] = [];
  let effects: readonly ProbeEffectView[] = [];
  let resources: readonly ProbeResourceView[] = [];
  return {
    recordResource(r) {
      const self = src.self();
      if (self === null || r.entityId !== self.entityId) return;
      resources = [...resources, { tick: r.tick, hp: r.hp, mp: r.mp, mpMax: r.mpMax }].slice(-RESOURCE_LOG_SIZE);
    },
    resourceSyncs: () => resources.map((r) => ({ ...r })),
    overlays: () => src.overlays?.() ?? null,
    tutorial: () => tutorialView(src.self()?.tutorial),
    screenAt(x, y) {
      const p = src.screenAt?.(x, y) ?? null;
      return p === null ? null : { x: p.x, y: p.y };
    },
    recordHit(hit) {
      const self = src.self();
      if (self === null || hit.targetId !== self.entityId) return;
      hits = [...hits, hitView(src, hit, self)].slice(-HIT_LOG_SIZE);
    },
    hitsTaken: () => hits.map((h) => ({ ...h })),
    recordEffect(fx) {
      const self = src.self();
      if (self === null || fx.targetId !== self.entityId) return;
      effects = [...effects, { tick: fx.tick, statusId: fx.statusId, sourceSkillId: fx.sourceSkillId, expiresAtUnixMs: fx.expiresAtUnixMs }].slice(-HIT_LOG_SIZE);
    },
    effectsTaken: () => effects.map((e) => ({ ...e })),
    predicted() {
      const p = src.predicted?.() ?? null;
      return p === null ? null : { x: p.x, y: p.y };
    },
    self() {
      const s = src.self();
      if (s === null) return null;
      return { id: String(s.entityId), name: s.name, x: s.position.xMm / MM_PER_M, y: s.position.yMm / MM_PER_M, hp: s.hp, hpMax: s.hpMax, alive: s.lifeState === LifeState.ALIVE };
    },
    stats() {
      return Object.fromEntries(src.self()?.stats ?? []);
    },
    entities() {
      return [...src.entities().values()].map((e) => ({
        id: String(e.id),
        kind: kindOf(e.kind),
        name: e.name,
        templateId: e.templateId,
        x: e.position.xMm / MM_PER_M,
        y: e.position.yMm / MM_PER_M,
        hp: e.hp,
        hpMax: e.hpMax,
        alive: e.lifeState === LifeState.ALIVE,
      }));
    },
    castActions: () => [...(src.castActions?.() ?? [])],
    casts: () => [...src.entities().values()].flatMap((e) => (e.casting ? [castView(e, e.casting)] : [])),
    net: () => src.net(),
    recordDeath(id, tick) {
      deaths.push({ id: String(id), tick });
    },
    deaths: () => deaths.map((d) => ({ ...d })),
    corrections: () =>
      (src.corrections?.() ?? []).map((c) => ({
        tick: c.tick,
        reason: CorrectionReason[c.reason] ?? String(c.reason),
        errorM: c.errorMm / MM_PER_M,
        action: c.action,
        ...(c.position === undefined ? {} : { x: c.position.xMm / MM_PER_M, y: c.position.yMm / MM_PER_M }),
        ...(c.facingMdeg === undefined ? {} : { facingMdeg: c.facingMdeg }),
        ...(c.lastAcceptedSeq === undefined ? {} : { lastAcceptedSeq: c.lastAcceptedSeq }),
        ...(c.atMs === undefined ? {} : { t: c.atMs }),
      })),
    sends: () => [...(src.sends?.() ?? [])],
  };
}
