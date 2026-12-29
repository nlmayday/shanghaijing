// 模拟世界源：没有服务端时（A 线世界循环未部署）给世界页喂一份“服务端快照”与每 tick 的移动增量，
// 走的是与真实下行完全相同的状态层入口（applyEnvelope），所以插值、预测、选怪全都经过真实代码。
// 怪物只做确定性的随机游走，不响应攻击意图；不产生任何权威结果。怪物放在身边时另跑一个最小的假战斗
// （mock-combat.ts），只为验证动作与打击感的画面。
import { create } from "@bufbuild/protobuf";
import { EnvelopeSchema, type Envelope } from "../gen/shj/v1/common_pb";
import { EntityKind, EntityRefSchema } from "../gen/shj/v1/common_types_pb";
import { EffectStateSchema, LifeState } from "../gen/shj/v1/world_combat_pb";
import {
  EntityAppearanceSchema,
  EntityLeftSchema,
  EntityMoveSchema,
  LeaveReason,
  MoveState,
  SelfStateSchema,
  SnapshotReason,
  WorldSnapshotSchema,
  WorldEventSchema,
  WorldTickUpdateSchema,
  type EntityAppearance,
  type EntityMove,
  type WorldEvent,
} from "../gen/shj/v1/world_pb";
import type { DownlinkMessage } from "../net";
import { t } from "../i18n";
// 示例角色名等样例文案在样张文案表里，世界分包不带它；模拟源只在开发构建里，登记进来，名牌与 HUD 不显示键名。
import "../i18n/gallery-copy";
import { areasFromHash, mockGroundAreas } from "./mock-areas";
import { mockSpawnFrom, mockTemplatesFrom } from "./mock-map";
import { createMockCombat } from "./mock-combat";
import { createDefaultWorldStore } from "../state/world";
import protoConfig from "./data/proto-config.json";
import type { WorldFeed } from "./feed";
import { isStandable, MOVE_SPEED_STAT, type BakedMap } from "./predict";

const TICK_HZ = 20;
const MONSTER_SPEED_MM_S = 1500;
const MONSTER_HP = 100n;
const SELF_ID = 1n;
const FIRST_MONSTER_ID = 1000n;
const TEMPLATES = ["m101", "m102", "m103"] as const;
const SEED = 20261129;
const TURN_PERMILLE = 20;
const MM_PER_S = 1000;
const MM_PER_M = 1000;
const FULL_TURN_MDEG = 360_000;
const PERMILLE = 1000;
const BASIC_ATTACK_SKILL = "qmj_a1";

/**
 * 示例数据（方案 C 对照截图用，只在开发构建的模拟源里）：境界节点、修为、三个增益、门派技能 1、2 号已装配并解锁。
 * 都是展示用的样例，不参与任何结算（模拟源本来就不产生权威结果）。
 */
const SAMPLE_SELF = {
  nameKey: "loc.ui.gallery.sample.role_a",
  realmNode: 3,
  cultivation: { realmNode: 3, cultivation: 376n, cultivationRequired: 1000n },
  skills: ["qmj_a2", "qmj_q2"],
  statuses: ["shield", "move_speed", "damage_reduction"],
} as const;

interface Monster {
  readonly id: bigint;
  readonly template: string;
  x: number;
  y: number;
  angleMdeg: number;
}

function lcg(seed: number): () => number {
  let s = seed >>> 0 || 1;
  return () => {
    s = (Math.imul(s, 1664525) + 1013904223) >>> 0;
    return s / 0x1_0000_0000;
  };
}

const ref = (id: bigint) => create(EntityRefSchema, { entityId: id, kind: EntityKind.MONSTER });

function appearanceOf(m: Monster): EntityAppearance {
  return create(EntityAppearanceSchema, {
    ref: ref(m.id),
    name: m.template,
    templateId: m.template,
    move: moveOf(m, MoveState.IDLE),
    lifeState: LifeState.ALIVE,
    hp: MONSTER_HP,
    hpMax: MONSTER_HP,
  });
}

function moveOf(m: Monster, state: MoveState): EntityMove {
  return create(EntityMoveSchema, {
    entityId: m.id,
    position: { xMm: Math.round(m.x), yMm: Math.round(m.y) },
    facing: { angleMdeg: Math.round(m.angleMdeg) },
    state,
    speedMmS: state === MoveState.IDLE ? 0 : MONSTER_SPEED_MM_S,
  });
}

export interface MockFeedOptions {
  /** 把怪物放在出生点（自己）周围这么多米内，而不是刷怪圈里（镜头比选截图用）。 */
  readonly aroundSelfM?: number;
  /** 在出生点附近刷这么多个练功木桩（不走动、不参与假战斗，画面截图用）；不给时读 URL 参数 dummies。 */
  readonly dummies?: number;
  /** 在自己身边摆四块持续地面区域（P2-C12 样式预览）；不给时读 URL 参数 areas=1。 */
  readonly areas?: boolean;
}

const FIRST_DUMMY_ID = 900n;
/** 开发预览地面区域（&areas=1）一轮的时长：到期后按新时刻重发，收缩环与淡出循环可看。 */
const AREA_CYCLE_MS = 8000;
const DUMMY_HP = 1000n;
/** 木桩相对出生点的位置（毫米）：第一个在自己正前方（离镜头更近，看遮挡），其余绕一圈。 */
const DUMMY_OFFSETS_MM: readonly (readonly [number, number])[] = [[-800, -800], [2000, -600], [-600, 2000], [1800, 1800]];

/** 开发预览：#/world?dummies=2 在出生点附近刷两个木桩。 */
export function dummiesFromHash(hash: string): number {
  const n = Number(new URLSearchParams(hash.split("?")[1] ?? "").get("dummies"));
  return Number.isFinite(n) && n > 0 ? Math.min(Math.floor(n), DUMMY_OFFSETS_MM.length) : 0;
}

function dummyAppearances(count: number, at: { xMm: number; yMm: number }): EntityAppearance[] {
  return DUMMY_OFFSETS_MM.slice(0, count).map(([dx, dy], i) => {
    const id = FIRST_DUMMY_ID + BigInt(i);
    return create(EntityAppearanceSchema, {
      ref: create(EntityRefSchema, { entityId: id, kind: EntityKind.DUMMY }),
      name: "",
      templateId: "",
      move: create(EntityMoveSchema, { entityId: id, position: { xMm: at.xMm + dx, yMm: at.yMm + dy }, facing: { angleMdeg: 0 }, state: MoveState.IDLE, speedMmS: 0 }),
      lifeState: LifeState.ALIVE,
      hp: DUMMY_HP,
      hpMax: DUMMY_HP,
    });
  });
}

export function createMockFeed(bake: BakedMap, initialMonsters: number, options: MockFeedOptions = {}): WorldFeed {
  const store = createDefaultWorldStore();
  const rand = lcg(SEED);
  const monsters = new Map<bigint, Monster>();
  let nextId = FIRST_MONSTER_ID;
  let tick = 1;
  let pendingEntered: Monster[] = [];
  let pendingLeft: bigint[] = [];

  const at = mockSpawnFrom(globalThis.location?.hash ?? "");
  const templates = mockTemplatesFrom(globalThis.location?.hash ?? "", TEMPLATES);
  const spawnPoint = at === null ? (bake.spawnPoints[0] ?? { id: "", xMm: bake.widthMm / 2, yMm: bake.heightMm / 2 }) : { id: "", ...at };

  const place = (): Monster | null => {
    const circles = bake.spawnCircles.flatMap((c) => (c.shape.kind === "circle" ? [c.shape] : []));
    for (let tries = 0; tries < 40; tries += 1) {
      const c = circles.length > 0 ? circles[Math.floor(rand() * circles.length)] : undefined;
      const around = options.aroundSelfM === undefined ? null : { xMm: spawnPoint.xMm, yMm: spawnPoint.yMm, radiusMm: options.aroundSelfM * 1000 };
      const centre = around ?? c ?? { xMm: spawnPoint.xMm, yMm: spawnPoint.yMm, radiusMm: 12000 };
      const r = Math.sqrt(rand()) * centre.radiusMm;
      const a = rand() * Math.PI * 2;
      const x = centre.xMm + Math.cos(a) * r;
      const y = centre.yMm + Math.sin(a) * r;
      if (!isStandable(bake, Math.round(x), Math.round(y))) continue;
      const id = nextId;
      nextId += 1n;
      return { id, template: templates[Number(id) % templates.length] ?? "m101", x, y, angleMdeg: rand() * FULL_TURN_MDEG };
    }
    return null;
  };

  const add = (n: number): Monster[] => {
    const made: Monster[] = [];
    for (let i = 0; i < n; i += 1) {
      const m = place();
      if (m) {
        monsters.set(m.id, m);
        made.push(m);
      }
    }
    return made;
  };

  const envelope = (payload: Envelope["payload"]): Envelope => create(EnvelopeSchema, { serverTick: BigInt(tick), payload });

  const areasOn = options.areas ?? areasFromHash(globalThis.location?.hash ?? "");
  let areasUntil = 0;
  const renewAreas = (): WorldEvent[] => {
    const now = Date.now();
    if (!areasOn || now < areasUntil) return [];
    areasUntil = now + AREA_CYCLE_MS;
    return mockGroundAreas(spawnPoint, now, AREA_CYCLE_MS).map((value) => create(WorldEventSchema, { event: { case: "groundAreaUpsert", value } }));
  };

  const start = (): void => {
    const dummies = options.dummies ?? dummiesFromHash(globalThis.location?.hash ?? "");
    const visible = [...add(initialMonsters).map(appearanceOf), ...dummyAppearances(dummies, spawnPoint)];
    const self = create(SelfStateSchema, {
      entityId: SELF_ID,
      characterId: "mock-character",
      name: t(SAMPLE_SELF.nameKey),
      classId: "qmj",
      realmNode: SAMPLE_SELF.realmNode,
      cultivation: SAMPLE_SELF.cultivation,
      equippedSkillIds: [...SAMPLE_SELF.skills],
      unlockedSkillIds: [...SAMPLE_SELF.skills],
      effects: SAMPLE_SELF.statuses.map((statusId, i) => create(EffectStateSchema, { instanceId: BigInt(i + 1), targetEntityId: SELF_ID, statusId, stacks: 1 })),
      position: { xMm: spawnPoint.xMm, yMm: spawnPoint.yMm },
      facing: { angleMdeg: 0 },
      lifeState: LifeState.ALIVE,
      hp: 100n,
      hpMax: 100n,
      mp: 50n,
      mpMax: 50n,
      stats: [{ statId: MOVE_SPEED_STAT, value: BigInt(protoConfig.moveSpeedMmPerS) }],
      effectiveMoveSpeedMmS: BigInt(protoConfig.moveSpeedMmPerS),
      basicAttackSkillId: BASIC_ATTACK_SKILL,
    });
    if (areasOn) areasUntil = Date.now() + AREA_CYCLE_MS;
    const snapshot = create(WorldSnapshotSchema, {
      reason: SnapshotReason.ENTER,
      mapId: bake.mapId,
      mapInstanceId: "mock-instance",
      mapContentHash: bake.contentHash,
      tickHz: TICK_HZ,
      serverTimeUnixMs: BigInt(Date.now()),
      self,
      visible,
      groundAreas: areasOn ? mockGroundAreas(spawnPoint, areasUntil - AREA_CYCLE_MS, AREA_CYCLE_MS) : [],
    });
    store.applyEnvelope(envelope({ case: "worldSnapshot", value: snapshot }), performance.now());
  };

  const step = (m: Monster): EntityMove => {
    if (rand() * PERMILLE < TURN_PERMILLE) m.angleMdeg = rand() * FULL_TURN_MDEG;
    const rad = (m.angleMdeg / FULL_TURN_MDEG) * Math.PI * 2;
    const d = MONSTER_SPEED_MM_S / TICK_HZ;
    const nx = m.x + Math.cos(rad) * d;
    const ny = m.y + Math.sin(rad) * d;
    if (isStandable(bake, Math.round(nx), Math.round(ny))) {
      m.x = nx;
      m.y = ny;
      return moveOf(m, MoveState.WALKING);
    }
    m.angleMdeg = rand() * FULL_TURN_MDEG;
    return moveOf(m, MoveState.IDLE);
  };

  // 怪物放在身边时（画面验证用）跑一个最小战斗，事件同时进状态层与下行订阅者（表现层）。
  const combat = options.aroundSelfM === undefined ? null : createMockCombat({ selfId: SELF_ID, rand });
  const listeners = new Set<(m: DownlinkMessage) => void>();
  const fight = (): WorldEvent[] => {
    if (combat === null) return [];
    const units = [...monsters.values()].map((m) => ({ id: m.id, x: m.x / MM_PER_M, y: m.y / MM_PER_M }));
    const out = combat.step(performance.now(), { x: spawnPoint.xMm / MM_PER_M, y: spawnPoint.yMm / MM_PER_M }, units);
    for (const id of out.revive) {
      monsters.delete(id);
      pendingLeft = [...pendingLeft, id];
      pendingEntered = [...pendingEntered, ...add(1)];
    }
    return [...out.events];
  };

  const onTick = (): void => {
    tick += 1;
    const events = [...fight(), ...renewAreas()];
    const entered = pendingEntered.map(appearanceOf);
    const left = pendingLeft.map((id) => create(EntityLeftSchema, { entityId: id, reason: LeaveReason.OUT_OF_RANGE }));
    pendingEntered = [];
    pendingLeft = [];
    const moves = [...monsters.values()].map((m) => (combat?.holds(m.id) ? moveOf(m, MoveState.IDLE) : step(m)));
    const update = create(WorldTickUpdateSchema, { entered, left, moves, events });
    const env = envelope({ case: "worldTickUpdate", value: update });
    store.applyEnvelope(env, performance.now());
    for (const l of listeners) l({ envelope: env } as DownlinkMessage);
  };

  start();
  const timer = setInterval(onTick, MM_PER_S / TICK_HZ);

  return {
    store,
    simulated: true,
    sendIntent: () => "",
    subscribeDownlink: (l) => {
      listeners.add(l);
      return () => listeners.delete(l);
    },
    // 模拟源没有握手，也不下发纠正。
    correctionThresholdMm: () => null,
    pathMaxPoints: () => 0,
    netStatus: () => "simulated",
    setMonsterCount(n) {
      const want = Math.max(0, Math.floor(n));
      const have = monsters.size;
      if (want > have) pendingEntered = [...pendingEntered, ...add(want - have)];
      else {
        const drop = [...monsters.keys()].slice(want);
        drop.forEach((id) => monsters.delete(id));
        pendingLeft = [...pendingLeft, ...drop];
      }
    },
    dispose: () => clearInterval(timer),
  };
}
