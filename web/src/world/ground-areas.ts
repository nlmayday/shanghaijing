// C12 客户端预备（总指挥 2026-12-26）：持续地面区域的客户端状态与画面取数。字段按与后端商定的草案 GroundArea：
// area_id 与 GroundWarning.warning_id 同一 ID 空间；按 area_id 覆盖（敌我变化服务端重发 upsert）；随可见范围增删；
// 施放者离图或下线时提前以 CANCELLED 结束，死亡不提前结束。生成代码到了以后，只把 GroundAreaUpsert、GroundAreaRemoved、
// WorldSnapshot.ground_areas 换成这里的类型接进世界状态。表一律不原地修改，每次返回新表。
import { create } from "@bufbuild/protobuf";
import { GroundAreaKind as ProtoKind, WarningShapeSchema, type GroundArea as ProtoGroundArea, type WarningShape } from "../gen/shj/v1/world_combat_pb";
import { stanceFromProto, type Stance } from "./skill-target";

export type GroundAreaKind = "unspecified" | "damage" | "heal" | "status" | "slow";

export interface GroundArea {
  readonly areaId: bigint;
  readonly casterEntityId: bigint;
  readonly skillId: string;
  readonly effectId: string;
  readonly shape: WarningShape;
  readonly startedAtUnixMs: number;
  readonly expiresAtUnixMs: number;
  readonly kind: GroundAreaKind;
  /** 对自己的敌我，服务端按观察者算。 */
  readonly stance: Stance;
  /** 同一次施放产生的几块区域共用（风缚场两块），客户端按它合在一起画。 */
  readonly rootEventId: bigint;
  readonly tickIntervalMs: number;
}

export type GroundAreaTable = ReadonlyMap<bigint, GroundArea>;

export function upsertGroundArea(table: GroundAreaTable, area: GroundArea): GroundAreaTable {
  return new Map(table).set(area.areaId, area);
}

/** 到期、取消、离开可见范围都去掉；不存在的 id 原样返回。 */
export function removeGroundArea(table: GroundAreaTable, areaId: bigint): GroundAreaTable {
  if (!table.has(areaId)) return table;
  const next = new Map(table);
  next.delete(areaId);
  return next;
}

/** 快照整体替换（进图、换线）。 */
export function replaceGroundAreas(areas: readonly GroundArea[]): GroundAreaTable {
  return new Map(areas.map((a) => [a.areaId, a]));
}

export interface GroundAreaView {
  readonly areaId: bigint;
  readonly rootEventId: bigint;
  readonly casterEntityId: bigint;
  readonly shape: WarningShape;
  readonly kind: GroundAreaKind;
  readonly stance: Stance;
  /** 0 到 1：开始到到期。 */
  readonly progress: number;
  readonly remainingMs: number;
  /** 开始以来的毫秒数（跳动脉冲按它对齐）。 */
  readonly elapsedMs: number;
  /** 跳动间隔；0 表示不跳。 */
  readonly tickIntervalMs: number;
}

const byRootThenId = (a: GroundArea, b: GroundArea): number => (a.rootEventId === b.rootEventId ? Number(a.areaId - b.areaId) : Number(a.rootEventId - b.rootEventId));

/** 当前该画的区域：已开始、未到期；同一根事件相邻。服务端时钟未知时不画。 */
export function groundAreaViews(table: GroundAreaTable, serverNowMs: number | null): GroundAreaView[] {
  if (serverNowMs === null) return [];
  return [...table.values()]
    .filter((a) => serverNowMs >= a.startedAtUnixMs && serverNowMs < a.expiresAtUnixMs)
    .sort(byRootThenId)
    .map((a) => {
      const span = a.expiresAtUnixMs - a.startedAtUnixMs;
      return {
        areaId: a.areaId,
        rootEventId: a.rootEventId,
        casterEntityId: a.casterEntityId,
        shape: a.shape,
        kind: a.kind,
        stance: a.stance,
        progress: span > 0 ? (serverNowMs - a.startedAtUnixMs) / span : 1,
        remainingMs: a.expiresAtUnixMs - serverNowMs,
        elapsedMs: serverNowMs - a.startedAtUnixMs,
        tickIntervalMs: a.tickIntervalMs,
      };
    });
}

const KINDS: Readonly<Record<ProtoKind, GroundAreaKind>> = {
  [ProtoKind.UNSPECIFIED]: "unspecified",
  [ProtoKind.DAMAGE]: "damage",
  [ProtoKind.HEAL]: "heal",
  [ProtoKind.STATUS]: "status",
  [ProtoKind.SLOW]: "slow",
};

const EMPTY_SHAPE = create(WarningShapeSchema, {});

/** 世界状态里的协议 GroundArea → 客户端形状；没见过的种类按 unspecified、敌我按 unknown。 */
export function groundAreaFromProto(p: ProtoGroundArea): GroundArea {
  return {
    areaId: p.areaId,
    casterEntityId: p.casterEntityId,
    skillId: p.skillId,
    effectId: p.effectId,
    shape: p.shape ?? EMPTY_SHAPE,
    startedAtUnixMs: Number(p.startedAtUnixMs),
    expiresAtUnixMs: Number(p.expiresAtUnixMs),
    kind: KINDS[p.kind] ?? "unspecified",
    stance: stanceFromProto(p.stance),
    rootEventId: p.rootEventId,
    tickIntervalMs: p.tickIntervalMs,
  };
}

/** 世界状态的协议表直接取当前该画的区域（每帧调用；区域数量很少）。 */
export function groundAreaViewsOf(table: ReadonlyMap<bigint, ProtoGroundArea>, serverNowMs: number | null): GroundAreaView[] {
  if (serverNowMs === null || table.size === 0) return [];
  return groundAreaViews(new Map([...table].map(([id, p]) => [id, groundAreaFromProto(p)])), serverNowMs);
}
