// 世界侧给 HUD 取数：把状态层、选中目标与自身位置整理成 HUD 的展示数据（P1-C09）。
// HUD 自己不引用状态层与协议；这里是唯一的转换点。
import type {
  HudDot,
  HudMapShape,
  HudSelf,
  HudStatus,
  HudTarget,
  HudTargetKind,
  HudView,
  HudZone,
  NetLevel,
} from "../app/panels/hud/hud-types";
import type { ConnectionStatus } from "../net/connection";
import { EntityKind } from "../gen/shj/v1/common_types_pb";
import { LifeState, type EffectState } from "../gen/shj/v1/world_combat_pb";
import type { SelfStatus, WorldEntity, WorldState } from "../state/world";
import { nextTargetId, type CycleCandidate } from "./input/cycle-target";
import type { BakedMap } from "./predict";

/** 先按连接状态粗分：在线正常；连接中、重连中弱网；其余断开。真实延迟留给 UI-HUD-009（P1-C12）。 */
export function netLevelOf(status: ConnectionStatus): NetLevel {
  switch (status) {
    case "online":
      return "ok";
    case "connecting":
    case "handshaking":
    case "reconnecting":
      return "weak";
    default:
      return "down";
  }
}

export interface Metres {
  readonly x: number;
  readonly y: number;
}

const MM_PER_M = 1000;
const TENTH = 10;

const toMetres = (mm: number): number => Math.round((mm / MM_PER_M) * TENTH) / TENTH;
const round1 = (m: number): number => Math.round(m * TENTH) / TENTH;

function statusesOf(effects: readonly EffectState[]): readonly HudStatus[] {
  return effects.map((e) => ({ statusId: e.statusId, stacks: e.stacks }));
}

function selfOf(s: SelfStatus): HudSelf {
  return {
    name: s.name,
    realmNode: s.realmNode,
    hp: s.hp,
    hpMax: s.hpMax,
    mp: s.mp,
    mpMax: s.mpMax,
    shield: s.shieldTotal,
    alive: s.lifeState === LifeState.ALIVE,
    inSafeZone: s.inSafeZone,
    statuses: statusesOf(s.effects),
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

function targetOf(e: WorldEntity, self: Metres): HudTarget | null {
  const kind = kindOf(e.kind);
  if (kind === null || e.lifeState !== LifeState.ALIVE) return null;
  return {
    id: e.id.toString(),
    kind,
    name: e.name,
    templateId: e.templateId,
    hp: e.hp,
    hpMax: e.hpMax,
    shield: e.shieldTotal,
    distanceM: round1(Math.hypot(e.position.xMm / MM_PER_M - self.x, e.position.yMm / MM_PER_M - self.y)),
    statuses: statusesOf(e.effects),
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

export function readHudView(state: WorldState, selected: bigint | null, self: Metres, net: NetLevel): HudView {
  const selfPos = { x: round1(self.x), y: round1(self.y) };
  if (state.self === null) {
    return { phase: net === "down" ? "error" : "loading", self: null, target: null, net, selfPos, dots: [], canCycle: false };
  }
  const picked = selected === null ? undefined : state.entities.get(selected);
  const me = selfOf(state.self);
  return {
    phase: "ready",
    self: me,
    target: picked ? targetOf(picked, self) : null,
    net,
    selfPos,
    dots: dotsOf(state.entities),
    canCycle: me.alive && cycleCandidates(state).length > 0,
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
export function pickCycleTarget(state: WorldState, self: Metres, selected: bigint | null): bigint | null {
  return nextTargetId(cycleCandidates(state), { xMm: self.x * MM_PER_M, yMm: self.y * MM_PER_M }, selected);
}

export function mapShapeOf(bake: BakedMap): HudMapShape {
  const zones: HudZone[] = bake.safeZones.map(({ shape }) =>
    shape.kind === "circle"
      ? { kind: "circle", x: shape.xMm / MM_PER_M, y: shape.yMm / MM_PER_M, r: shape.radiusMm / MM_PER_M }
      : { kind: "polygon", points: shape.pointsMm.map(([x, y]) => [x / MM_PER_M, y / MM_PER_M] as const) },
  );
  return { widthM: bake.widthMm / MM_PER_M, heightM: bake.heightMm / MM_PER_M, safeZones: zones };
}
