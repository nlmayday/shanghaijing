// 只读调试对象（P1-C14）：e2e 断言读实体表、自身、连接状态与死亡 tick，不比截图。
// 只在开发与 devhost 构建里由世界页挂到 window.__shjDebug；正式构建不打包（与调试面板同一开关）。
import { EntityKind } from "../gen/shj/v1/common_types_pb";
import { LifeState } from "../gen/shj/v1/world_combat_pb";
import { CorrectionReason } from "../gen/shj/v1/world_pb";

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
}

export interface ProbeCorrection {
  readonly tick: number;
  readonly reason: CorrectionReason;
  readonly errorMm: number;
  readonly action: "snap" | "smooth";
}

export interface ProbeSource {
  readonly self: () => ProbeSelf | null;
  readonly entities: () => ReadonlyMap<bigint, ProbeEntity>;
  readonly net: () => string;
  /** 本人位置纠正记录（预测器）；没有预测器时不给。 */
  readonly corrections?: () => readonly ProbeCorrection[];
  /** 本地预测的实时位置（米，画面上的位置）；没有自身时为 null。 */
  readonly predicted?: () => { readonly x: number; readonly y: number } | null;
}

export interface ProbeCorrectionView {
  readonly tick: number;
  /** 原因名（BUDGET、JUMP、BLOCKED、OUT_OF_BOUNDS、LAG、DRIFT）。 */
  readonly reason: string;
  readonly errorM: number;
  readonly action: "snap" | "smooth";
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
export interface ProbeHit {
  readonly tick: number;
  readonly sourceId: bigint;
  readonly targetId: bigint;
  readonly hpDamage: number;
  readonly lethal: boolean;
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
  entities(): readonly ProbeEntityView[];
  net(): string;
  /** 收到 EntityDied 时由世界会话调用：记下实体与服务端 tick。 */
  recordDeath(id: bigint, tick: number): void;
  deaths(): readonly { readonly id: string; readonly tick: number }[];
  /** 本人位置纠正（第 6 步“被拉回”定位用）。 */
  corrections(): readonly ProbeCorrectionView[];
  /** 收到 DamageDealt 时由世界会话调用；只记目标是本人的，记下当时来源与本人的坐标。 */
  recordHit(hit: ProbeHit): void;
  /** 本人最近受到的伤害（第 13 步查谁打死的）。 */
  hitsTaken(): readonly ProbeHitView[];
  /** 本地预测的实时位置（米）：调试面板 250 毫秒才刷新一次坐标，量停步、滑动要读这个。 */
  predicted(): { readonly x: number; readonly y: number } | null;
  /** 收到 ResourceSync 时由世界会话调用；只记本人的。 */
  recordResource(r: ProbeResource): void;
  /** 本人最近收到的资源同步（第 11 步灵力不涨时交给后端）。 */
  resourceSyncs(): readonly ProbeResourceView[];
}

const kindOf = (k: EntityKind): ProbeEntityView["kind"] => (k === EntityKind.PLAYER ? "player" : k === EntityKind.MONSTER ? "monster" : "other");

function hitView(src: ProbeSource, hit: ProbeHit, self: ProbeSelf): ProbeHitView {
  const from = src.entities().get(hit.sourceId);
  return {
    tick: hit.tick,
    sourceId: String(hit.sourceId),
    sourceKind: from === undefined ? null : kindOf(from.kind),
    templateId: from === undefined ? null : from.templateId,
    sourceX: from === undefined ? null : from.position.xMm / MM_PER_M,
    sourceY: from === undefined ? null : from.position.yMm / MM_PER_M,
    selfX: self.position.xMm / MM_PER_M,
    selfY: self.position.yMm / MM_PER_M,
    hpDamage: hit.hpDamage,
    lethal: hit.lethal,
  };
}

export function createDebugProbe(src: ProbeSource): DebugProbe {
  const deaths: { id: string; tick: number }[] = [];
  let hits: readonly ProbeHitView[] = [];
  let resources: readonly ProbeResourceView[] = [];
  return {
    recordResource(r) {
      const self = src.self();
      if (self === null || r.entityId !== self.entityId) return;
      resources = [...resources, { tick: r.tick, hp: r.hp, mp: r.mp, mpMax: r.mpMax }].slice(-RESOURCE_LOG_SIZE);
    },
    resourceSyncs: () => resources.map((r) => ({ ...r })),
    recordHit(hit) {
      const self = src.self();
      if (self === null || hit.targetId !== self.entityId) return;
      hits = [...hits, hitView(src, hit, self)].slice(-HIT_LOG_SIZE);
    },
    hitsTaken: () => hits.map((h) => ({ ...h })),
    predicted() {
      const p = src.predicted?.() ?? null;
      return p === null ? null : { x: p.x, y: p.y };
    },
    self() {
      const s = src.self();
      if (s === null) return null;
      return { id: String(s.entityId), name: s.name, x: s.position.xMm / MM_PER_M, y: s.position.yMm / MM_PER_M, hp: s.hp, hpMax: s.hpMax, alive: s.lifeState === LifeState.ALIVE };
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
    net: () => src.net(),
    recordDeath(id, tick) {
      deaths.push({ id: String(id), tick });
    },
    deaths: () => deaths.map((d) => ({ ...d })),
    corrections: () =>
      (src.corrections?.() ?? []).map((c) => ({ tick: c.tick, reason: CorrectionReason[c.reason] ?? String(c.reason), errorM: c.errorMm / MM_PER_M, action: c.action })),
  };
}
