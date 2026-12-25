// 技能表现试验用的脚本化世界源（只在开发页 #/dev/fx 用）：一个自己加四个不动的木桩，
// 按 playground-skills.json 的几何放技能：施法开始 → 前摇 → 提交时按同一几何命中，事件走与真实下行相同的状态层入口。
import { create } from "@bufbuild/protobuf";
import { EnvelopeSchema, type Envelope } from "../../gen/shj/v1/common_pb";
import { EntityKind, EntityRefSchema } from "../../gen/shj/v1/common_types_pb";
import {
  CastOutcome,
  CastStartedSchema,
  DamageDealtSchema,
  GroundWarningReason,
  GroundWarningSchema,
  LifeState,
  ShapeKind,
  SkillResolvedSchema,
} from "../../gen/shj/v1/world_combat_pb";
import {
  EntityAppearanceSchema,
  EntityMoveSchema,
  MonsterRank,
  MoveState,
  SelfStateSchema,
  SnapshotReason,
  WorldEventSchema,
  WorldSnapshotSchema,
  WorldTickUpdateSchema,
  type WorldEvent,
} from "../../gen/shj/v1/world_pb";
import { QuestObjectiveSchema, QuestState, QuestTrackSchema, type QuestTrack } from "../../gen/shj/v1/world_progress_pb";
import type { DownlinkMessage } from "../../net";
import { createDefaultWorldStore } from "../../state/world";
import type { WorldFeed } from "../feed";
import { MOVE_SPEED_STAT, type BakedMap } from "../predict";
import skillTable from "./playground-skills.json";

const MM_PER_M = 1000;
const MDEG_PER_DEG = 1000;
const SELF_ID = 1n;
const TICK_HZ = 20;
const DUMMY_HP = 100000n;
const HIT_DAMAGE = 1280n;
const TICK_DAMAGE = 96n;
const ZONE_TICK_MS = 1000;
const ZONE_TICKS = 3;
const RESOLVE_SLACK_MS = 0;

interface Dummy {
  readonly id: bigint;
  readonly x: number;
  readonly y: number;
  hp: bigint;
}

/** 木桩相对自己的位置（米，自己朝东）：近处三只（扇形内两只、扇形外一只）与远处一只。 */
const DUMMY_OFFSETS: readonly { readonly dx: number; readonly dy: number }[] = [
  { dx: 1.8, dy: 0 },
  { dx: 1.5, dy: 1.0 },
  { dx: 0.7, dy: 2.2 },
  { dx: 6, dy: 0 },
];

/** 贴身示例（#/dev/fx?stack=1）：第一只木桩贴在自己身边，两块名字条重叠被错开，用来看伤害数字是否越过名字条簇。 */
const CLOSE_DUMMY_OFFSET = { dx: 0.5, dy: 0 };

interface PlaygroundSkill {
  readonly id: string;
  readonly shape: string;
  readonly radius: number | null;
  readonly angle: number | null;
  readonly windupMs: number;
  readonly rangeM: number;
  readonly center: string;
  readonly pick: string;
}

export interface ScriptedFeed extends WorldFeed {
  readonly skills: readonly PlaygroundSkill[];
  /** 放一个技能；返回前摇加最长持续的毫秒数，页面据此排队下一个。 */
  play(skillId: string): number;
  dummyIds(): readonly bigint[];
  /** 试验页样例（P2-C23）：在前两只怪脚下各发一条地面预警（回响、裂地），从现在起 leadMs 后落地。 */
  groundWarnings(leadMs: number): void;
}

/** 试验页的异种词缀样例（P2-C24）：前两只怪依次是稀有带回响、精英带裂地。 */
const SAMPLE_AFFIXES = [
  { rank: MonsterRank.RARE, affixId: "echo", affixNameKey: "loc.monster.affix.echo.name", reason: GroundWarningReason.AFFIX_ECHO, radiusM: 3 },
  { rank: MonsterRank.ELITE, affixId: "rift", affixNameKey: "loc.monster.affix.rift.name", reason: GroundWarningReason.AFFIX_RIFT, radiusM: 4 },
] as const;

const toMm = (m: number): number => Math.round(m * MM_PER_M);

function insideSector(o: { x: number; y: number }, p: Dummy, radius: number, angleDeg: number): boolean {
  const dx = p.x - o.x;
  const dy = p.y - o.y;
  if (Math.hypot(dx, dy) > radius) return false;
  const off = Math.abs((Math.atan2(dy, dx) * 180) / Math.PI);
  return off <= angleDeg / 2;
}

/** 试验页的任务交互点（米，相对出生点）：自己带一条进行中的任务，目标是这些点（光圈截图用）。 */
export interface ScriptedQuestPoint {
  readonly dx: number;
  readonly dy: number;
}

export function createScriptedFeed(bake: BakedMap, opts: { readonly closeDummy?: boolean; readonly questPoints?: readonly ScriptedQuestPoint[]; readonly affixes?: boolean } = {}): ScriptedFeed {
  const store = createDefaultWorldStore();
  const listeners = new Set<(m: DownlinkMessage) => void>();
  const spawn = bake.spawnPoints[0] ?? { id: "", xMm: bake.widthMm / 2, yMm: bake.heightMm / 2 };
  const origin = { x: spawn.xMm / MM_PER_M, y: spawn.yMm / MM_PER_M };
  const dummyOffsets = opts.closeDummy === true ? [CLOSE_DUMMY_OFFSET, ...DUMMY_OFFSETS.slice(1)] : DUMMY_OFFSETS;
  const dummies: Dummy[] = dummyOffsets.map((o, i) => ({ id: 2001n + BigInt(i), x: origin.x + o.dx, y: origin.y + o.dy, hp: DUMMY_HP }));
  const timers = new Set<ReturnType<typeof setTimeout>>();
  let tick = 1;
  let rootId = 100n;
  const skills = skillTable.skills as readonly PlaygroundSkill[];

  const envelope = (payload: Envelope["payload"]): Envelope => create(EnvelopeSchema, { serverTick: BigInt(tick), payload });
  const emit = (events: WorldEvent[]): void => {
    tick += 1;
    const env = envelope({ case: "worldTickUpdate", value: create(WorldTickUpdateSchema, { events }) });
    store.applyEnvelope(env, performance.now());
    for (const l of listeners) l({ envelope: env } as DownlinkMessage);
  };
  const later = (ms: number, fn: () => void): void => {
    const h = setTimeout(() => {
      timers.delete(h);
      fn();
    }, ms);
    timers.add(h);
  };

  const affixFields = (i: number) => {
    const a = opts.affixes === true ? SAMPLE_AFFIXES[i] : undefined;
    return a === undefined ? {} : { rank: a.rank, affixId: a.affixId, affixNameKey: a.affixNameKey };
  };
  const appearance = (d: Dummy, i: number) =>
    create(EntityAppearanceSchema, {
      ...affixFields(i),
      ref: create(EntityRefSchema, { entityId: d.id, kind: EntityKind.MONSTER }),
      name: "m101",
      templateId: "m101",
      move: create(EntityMoveSchema, { entityId: d.id, position: { xMm: toMm(d.x), yMm: toMm(d.y) }, facing: { angleMdeg: 180 * MDEG_PER_DEG }, state: MoveState.IDLE, speedMmS: 0 }),
      lifeState: LifeState.ALIVE,
      hp: DUMMY_HP,
      hpMax: DUMMY_HP,
    });

  const self = create(SelfStateSchema, {
    entityId: SELF_ID,
    characterId: "fx-playground",
    name: "qmj",
    classId: "qmj",
    position: { xMm: spawn.xMm, yMm: spawn.yMm },
    facing: { angleMdeg: 0 },
    lifeState: LifeState.ALIVE,
    hp: 1000n,
    hpMax: 1000n,
    mp: 90n,
    mpMax: 90n,
    stats: [{ statId: MOVE_SPEED_STAT, value: 5000n }],
    effectiveMoveSpeedMmS: 5000n,
    basicAttackSkillId: "qmj_a0",
    quests: scriptedQuests(bake.mapId, origin, opts.questPoints ?? []),
  });
  store.applyEnvelope(
    envelope({
      case: "worldSnapshot",
      value: create(WorldSnapshotSchema, {
        reason: SnapshotReason.ENTER,
        mapId: bake.mapId,
        mapInstanceId: "fx-playground",
        mapContentHash: bake.contentHash,
        tickHz: TICK_HZ,
        serverTimeUnixMs: BigInt(Date.now()),
        self,
        visible: dummies.map(appearance),
      }),
    }),
    performance.now(),
  );

  const kindOf = (shape: string): ShapeKind => (shape === "CIRCLE" ? ShapeKind.CIRCLE : shape === "SECTOR" ? ShapeKind.SECTOR : ShapeKind.SINGLE);

  const damage = (root: bigint, skillId: string, d: Dummy, amount: bigint, type: string, critical: boolean): WorldEvent => {
    d.hp -= amount;
    return create(WorldEventSchema, {
      event: {
        case: "damageDealt",
        value: create(DamageDealtSchema, { eventId: root * 100n + d.id, rootEventId: root, sourceEntityId: SELF_ID, targetEntityId: d.id, skillId, damageType: type, critical, hpDamage: amount, targetHpAfter: d.hp }),
      },
    });
  };

  const play = (skillId: string): number => {
    const s = skills.find((k) => k.id === skillId);
    if (s === undefined) throw new Error(`unknown playground skill ${skillId}`);
    const sorted = [...dummies].sort((a, b) => Math.hypot(a.x - origin.x, a.y - origin.y) - Math.hypot(b.x - origin.x, b.y - origin.y));
    const target = (s.pick === "far" ? sorted[sorted.length - 1] : sorted[0]) as Dummy;
    const root = rootId;
    rootId += 1n;
    const around = s.center === "target" ? { x: target.x, y: target.y } : origin;
    const kind = kindOf(s.shape);
    const warning = {
      kind,
      origin: { xMm: toMm(around.x), yMm: toMm(around.y) },
      facing: { angleMdeg: 0 },
      radiusMm: s.radius === null ? toMm(s.rangeM) : toMm(s.radius),
      angleMdeg: (s.angle ?? 0) * MDEG_PER_DEG,
      targetEntityId: kind === ShapeKind.SINGLE ? target.id : 0n,
      cueId: "",
    };
    emit([
      create(WorldEventSchema, {
        event: {
          case: "castStarted",
          value: create(CastStartedSchema, { rootEventId: root, casterEntityId: SELF_ID, skillId, targetEntityId: target.id, windupMs: s.windupMs, commitAtMs: s.windupMs, windupRemainingMs: s.windupMs, warning }),
        },
      }),
    ]);
    const hitTargets = (): Dummy[] => {
      if (kind === ShapeKind.SINGLE) return [target];
      if (kind === ShapeKind.CIRCLE) return dummies.filter((d) => Math.hypot(d.x - around.x, d.y - around.y) <= (s.radius ?? 0));
      return dummies.filter((d) => insideSector(origin, d, s.radius ?? 0, s.angle ?? 0));
    };
    later(s.windupMs + RESOLVE_SLACK_MS, () => {
      const hits = skillId === "qmj_q2" ? [] : hitTargets();
      emit([
        create(WorldEventSchema, {
          event: { case: "skillResolved", value: create(SkillResolvedSchema, { rootEventId: root, casterEntityId: SELF_ID, skillId, outcome: CastOutcome.COMMITTED, hitEntityIds: hits.map((d) => d.id) }) },
        }),
        ...hits.map((d, i) => damage(root, skillId, d, HIT_DAMAGE, "DIRECT", skillId === "qmj_a3" && i === 0)),
      ]);
    });
    if (skillId !== "qmj_q2") return s.windupMs + ZONE_TICK_MS;
    for (let k = 1; k <= ZONE_TICKS; k += 1) {
      later(s.windupMs + k * ZONE_TICK_MS, () => emit(hitTargets().map((d) => damage(root, skillId, d, TICK_DAMAGE, "PERSISTENT", false))));
    }
    return s.windupMs + (ZONE_TICKS + 1) * ZONE_TICK_MS;
  };

  return {
    store,
    simulated: true,
    skills,
    play,
    dummyIds: () => dummies.map((d) => d.id),
    sendIntent: () => "",
    subscribeDownlink: (l) => {
      listeners.add(l);
      return () => listeners.delete(l);
    },
    correctionThresholdMm: () => null,
    pathMaxPoints: () => 0,
    netStatus: () => "simulated",
    groundWarnings: (leadMs) => {
      const now = BigInt(Math.round(store.serverUnixMs(performance.now())));
      let n = 0;
      const events = SAMPLE_AFFIXES.flatMap((a, idx) => {
        const d = dummies[idx];
        if (d === undefined) return [];
        n += 1;
        const shape = { kind: ShapeKind.CIRCLE, origin: { xMm: toMm(d.x), yMm: toMm(d.y) }, facing: { angleMdeg: 0 }, radiusMm: toMm(a.radiusM) };
        const value = create(GroundWarningSchema, { warningId: BigInt(tick * 10 + n), shape, sourceEntityId: d.id, reason: a.reason, startsAtUnixMs: now, landsAtUnixMs: now + BigInt(leadMs) });
        return [create(WorldEventSchema, { event: { case: "groundWarning", value } })];
      });
      emit(events);
    },
    dispose: () => {
      for (const h of timers) clearTimeout(h);
      timers.clear();
    },
  };
}

/** 一条进行中的交互任务，每个点一个未完成的目标；没有点时不带任务。 */
function scriptedQuests(mapId: string, origin: { readonly x: number; readonly y: number }, points: readonly ScriptedQuestPoint[]): QuestTrack[] {
  if (points.length === 0) return [];
  const objectives = points.map((p, i) =>
    create(QuestObjectiveSchema, {
      objectiveId: `fx_point_${i + 1}`,
      required: 1n,
      targetMapId: mapId,
      targetPosition: { xMm: toMm(origin.x + p.dx), yMm: toMm(origin.y + p.dy) },
      interactMarkerId: `fx_marker_${i + 1}`,
    }),
  );
  return [create(QuestTrackSchema, { questId: "fx_quest", state: QuestState.ACTIVE, objectives, tracked: true })];
}
