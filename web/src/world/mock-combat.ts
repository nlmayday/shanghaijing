// 模拟源的最小战斗（只在开发构建、怪物放在身边时用，给动作与打击感的画面验证）：自己轮流放剑修技能打身边的怪，
// 身边的怪周期性咬自己；怪被打死播死亡，过一会儿重新刷。事件走与真实下行相同的形状，数值是假的，不是权威结果。
import { create } from "@bufbuild/protobuf";
import {
  CastOutcome,
  CastStartedSchema,
  DamageDealtSchema,
  EntityDiedSchema,
  LifeState,
  ShapeKind,
  SkillResolvedSchema,
} from "../gen/shj/v1/world_combat_pb";
import { WorldEventSchema, type WorldEvent } from "../gen/shj/v1/world_pb";
import skillTable from "./testing/playground-skills.json";

const MM_PER_M = 1000;
const MDEG_PER_DEG = 1000;
const SELF_PERIOD_MS = 1300;
const MONSTER_PERIOD_MS = 1700;
/** P1-S07 定的参考时长：怪物普攻前摇、后摇各 350；剑修普攻前摇 100、后摇 150（配置合入前模拟源先用它，画面只读事件里的时刻）。 */
const MONSTER_WINDUP_MS = 350;
const MONSTER_RECOVERY_MS = 350;
const BASIC_SKILL = "qmj_a0";
const BASIC_WINDUP_MS = 100;
const BASIC_RECOVERY_MS = 150;
const MONSTER_SKILL = "mock_monster_bite";
const MONSTER_REACH_M = 3;
const SELF_REACH_M = 6;
const MONSTER_HP = 100;
const SELF_HP = 100;
const SELF_HP_FLOOR = 30;
const HIT_MIN = 14;
const HIT_SPAN = 14;
const MONSTER_HIT = 7;
const CRIT_CHANCE = 0.25;
const CRIT_GAIN = 2;
const REVIVE_MS = 3500;
const ZONE_TICKS = 3;
const ZONE_TICK_MS = 1000;
const ZONE_SKILL = "qmj_q2";
const ROTATION = ["qmj_a0", "qmj_a0", "qmj_a1", "qmj_a0", "qmj_a2", "qmj_s1", "qmj_a0", "qmj_q2", "qmj_a0", "qmj_a3", "qmj_q1"] as const;

export interface MockUnit {
  readonly id: bigint;
  readonly x: number;
  readonly y: number;
}

export interface CombatStep {
  readonly events: readonly WorldEvent[];
  /** 死透了要重新刷的怪。 */
  readonly revive: readonly bigint[];
}

export interface MockCombat {
  step(nowMs: number, self: { x: number; y: number }, monsters: readonly MockUnit[]): CombatStep;
  /** 正在战斗或已死的怪不再随机游走。 */
  holds(id: bigint): boolean;
}

export interface MockCombatOptions {
  readonly selfId: bigint;
  readonly rand: () => number;
}

interface Skill {
  readonly id: string;
  readonly shape: string;
  readonly radius: number | null;
  readonly angle: number | null;
  readonly windupMs: number;
  readonly center: string;
}

const skills = (skillTable.skills as readonly Skill[]).map((s) => (s.id === BASIC_SKILL ? { ...s, windupMs: BASIC_WINDUP_MS } : s));
const toMm = (m: number): number => Math.round(m * MM_PER_M);
const ev = (event: WorldEvent["event"]): WorldEvent => create(WorldEventSchema, { event });
const dist = (a: { x: number; y: number }, b: { x: number; y: number }): number => Math.hypot(a.x - b.x, a.y - b.y);

export function createMockCombat(opts: MockCombatOptions): MockCombat {
  const hp = new Map<bigint, number>();
  const dead = new Map<bigint, number>();
  const engaged = new Set<bigint>();
  let queue: { at: number; run: () => WorldEvent[] }[] = [];
  let root = 1n;
  let selfHp = SELF_HP;
  let nextSelf = 0;
  let nextMonster = MONSTER_PERIOD_MS / 2;
  let turn = 0;
  let units: readonly MockUnit[] = [];

  const later = (at: number, run: () => WorldEvent[]): void => {
    queue = [...queue, { at, run }];
  };
  const alive = (m: MockUnit): boolean => !dead.has(m.id);

  const damageMonster = (r: bigint, skillId: string, m: MockUnit, type: string, now: number): WorldEvent[] => {
    if (dead.has(m.id)) return [];
    const critical = opts.rand() < CRIT_CHANCE;
    const base = HIT_MIN + Math.floor(opts.rand() * HIT_SPAN);
    const amount = type === "PERSISTENT" ? Math.ceil(base / 2) : base * (critical ? CRIT_GAIN : 1);
    const after = Math.max(0, (hp.get(m.id) ?? MONSTER_HP) - amount);
    hp.set(m.id, after);
    const lethal = after === 0;
    const out = [ev({ case: "damageDealt", value: create(DamageDealtSchema, { eventId: r * 100n + m.id, rootEventId: r, sourceEntityId: opts.selfId, targetEntityId: m.id, skillId, damageType: type, critical, hpDamage: BigInt(amount), targetHpAfter: BigInt(after), lethal }) })];
    if (!lethal) return out;
    dead.set(m.id, now);
    return [...out, ev({ case: "entityDied", value: create(EntityDiedSchema, { entityId: m.id, killerEntityId: opts.selfId, rootEventId: r, lifeState: LifeState.DEATH_COMMITTED }) })];
  };

  const hitTargets = (s: Skill, target: MockUnit, self: { x: number; y: number }): MockUnit[] => {
    if (s.shape === "SINGLE") return [target];
    const centre = s.center === "target" ? target : self;
    return units.filter((m) => alive(m) && dist(m, centre) <= (s.radius ?? 0));
  };

  const selfCast = (now: number, self: { x: number; y: number }, target: MockUnit): WorldEvent => {
    const s = skills.find((k) => k.id === ROTATION[turn % ROTATION.length]) ?? (skills[0] as Skill);
    turn += 1;
    const r = root;
    root += 1n;
    engaged.add(target.id);
    const centre = s.center === "target" ? target : self;
    const facing = Math.round((Math.atan2(target.y - self.y, target.x - self.x) * 180 * MDEG_PER_DEG) / Math.PI);
    const kind = s.shape === "CIRCLE" ? ShapeKind.CIRCLE : s.shape === "SECTOR" ? ShapeKind.SECTOR : ShapeKind.SINGLE;
    const warning = { kind, origin: { xMm: toMm(centre.x), yMm: toMm(centre.y) }, facing: { angleMdeg: facing }, radiusMm: toMm(s.radius ?? 2), angleMdeg: (s.angle ?? 0) * MDEG_PER_DEG, targetEntityId: kind === ShapeKind.SINGLE ? target.id : 0n, cueId: "" };
    later(now + s.windupMs, () => {
      const targets = s.id === ZONE_SKILL ? [] : hitTargets(s, target, self);
      const resolved = ev({ case: "skillResolved", value: create(SkillResolvedSchema, { rootEventId: r, casterEntityId: opts.selfId, skillId: s.id, outcome: CastOutcome.COMMITTED, hitEntityIds: targets.map((m) => m.id) }) });
      return [resolved, ...targets.flatMap((m) => damageMonster(r, s.id, m, "DIRECT", now + s.windupMs))];
    });
    if (s.id === ZONE_SKILL) {
      for (let k = 1; k <= ZONE_TICKS; k += 1) {
        const at = now + s.windupMs + k * ZONE_TICK_MS;
        later(at, () => hitTargets({ ...s, shape: "CIRCLE" }, target, self).flatMap((m) => damageMonster(r, s.id, m, "PERSISTENT", at)));
      }
    }
    return ev({ case: "castStarted", value: create(CastStartedSchema, { rootEventId: r, casterEntityId: opts.selfId, skillId: s.id, targetEntityId: target.id, windupMs: s.windupMs, commitAtMs: s.windupMs, recoveryMs: s.id === BASIC_SKILL ? BASIC_RECOVERY_MS : 0, windupRemainingMs: s.windupMs, warning }) });
  };

  const monsterCast = (now: number, m: MockUnit): WorldEvent => {
    const r = root;
    root += 1n;
    engaged.add(m.id);
    later(now + MONSTER_WINDUP_MS, () => {
      if (dead.has(m.id)) return [];
      selfHp = selfHp - MONSTER_HIT < SELF_HP_FLOOR ? SELF_HP : selfHp - MONSTER_HIT;
      return [ev({ case: "damageDealt", value: create(DamageDealtSchema, { eventId: r * 100n, rootEventId: r, sourceEntityId: m.id, targetEntityId: opts.selfId, skillId: MONSTER_SKILL, damageType: "DIRECT", hpDamage: BigInt(MONSTER_HIT), targetHpAfter: BigInt(selfHp) }) })];
    });
    return ev({ case: "castStarted", value: create(CastStartedSchema, { rootEventId: r, casterEntityId: m.id, skillId: MONSTER_SKILL, targetEntityId: opts.selfId, windupMs: MONSTER_WINDUP_MS, commitAtMs: MONSTER_WINDUP_MS, recoveryMs: MONSTER_RECOVERY_MS, windupRemainingMs: MONSTER_WINDUP_MS }) });
  };

  const nearest = (self: { x: number; y: number }, reach: number, skip: bigint | null): MockUnit | null => {
    const near = units.filter((m) => alive(m) && m.id !== skip && dist(m, self) <= reach).sort((a, b) => dist(a, self) - dist(b, self));
    return near[0] ?? null;
  };

  const due = (now: number): WorldEvent[] => {
    const ready = queue.filter((q) => q.at <= now);
    queue = queue.filter((q) => q.at > now);
    return ready.flatMap((q) => q.run());
  };

  return {
    step(now, self, monsters) {
      units = monsters;
      const events = due(now);
      const target = nearest(self, SELF_REACH_M, null);
      if (now >= nextSelf && target) {
        events.push(selfCast(now, self, target));
        nextSelf = now + SELF_PERIOD_MS;
      }
      const biter = nearest(self, MONSTER_REACH_M, null);
      if (now >= nextMonster && biter) {
        events.push(monsterCast(now, biter));
        nextMonster = now + MONSTER_PERIOD_MS;
      }
      const revive = [...dead].filter(([, at]) => now - at >= REVIVE_MS).map(([id]) => id);
      for (const id of revive) {
        dead.delete(id);
        hp.delete(id);
        engaged.delete(id);
      }
      return { events, revive };
    },
    holds: (id) => engaged.has(id) || dead.has(id),
  };
}
