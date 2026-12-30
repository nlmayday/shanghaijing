import { create } from "@bufbuild/protobuf";
import { describe, expect, it } from "vitest";
import { EntityKind } from "../gen/shj/v1/common_types_pb";
import { CastStartedSchema, EffectStateSchema, LifeState, StatusCategory } from "../gen/shj/v1/world_combat_pb";
import { EntityAppearanceSchema, EntityFlag, MonsterRank, MoveState, SelfStateSchema, SnapshotReason, type EntityAppearance } from "../gen/shj/v1/world_pb";
import { createWorldStore } from "../state/world";
import { QuestObjectiveSchema, QuestState, QuestTrackSchema } from "../gen/shj/v1/world_progress_pb";
import { appearance, snapshotEnvelope, TEST_PARAMS } from "../state/world/testing/fixtures";
import { ErrorCode } from "../gen/shj/v1/errors_pb";
import type { ConnectionStatus } from "../net/connection";
import { IDLE_LINK, type NetLevel } from "../app/panels/hud/hud-types";
import { BOSS_BAR_RANGE_M, cycleCandidates, mapShapeOf, netLevelOf, pickCycleTarget, readHudView, readNet } from "./hud-source";
import { parseBakedMap } from "./predict/bake-map";
import { readSampleJson } from "./predict/testing";

interface Over {
  readonly kind?: EntityKind;
  readonly templateId?: string;
  readonly name?: string;
  readonly life?: LifeState;
  readonly hp?: bigint;
  readonly shield?: bigint;
  readonly rank?: MonsterRank;
}

function entity(id: bigint, xMm: number, yMm: number, over: Over = {}): EntityAppearance {
  return create(EntityAppearanceSchema, {
    ref: { entityId: id, kind: over.kind ?? EntityKind.MONSTER },
    name: over.name ?? "",
    templateId: over.templateId ?? "m101",
    artId: over.templateId === undefined ? "MON_M101_DEFAULT_ART_V001" : "",
    move: { entityId: id, position: { xMm, yMm }, facing: { angleMdeg: 0 }, state: MoveState.IDLE, speedMmS: 0 },
    lifeState: over.life ?? LifeState.ALIVE,
    hp: over.hp ?? 60n,
    hpMax: 100n,
    shieldTotal: over.shield ?? 0n,
    effects: [create(EffectStateSchema, { instanceId: 5n, targetEntityId: id, statusId: "flaw", stacks: 2 })],
    rank: over.rank ?? MonsterRank.UNSPECIFIED,
  });
}

function world(visible: readonly EntityAppearance[], self: { life?: LifeState; safe?: boolean; respawnableAt?: number; pointKey?: string; cultivation?: readonly [number, number]; cultivationFull?: boolean; recallReadyAt?: number; combatUntil?: number; effects?: readonly { statusId: string; expiresAt: number }[] } = {}) {
  const store = createWorldStore(TEST_PARAMS);
  store.applyEnvelope(
    snapshotEnvelope(100, visible, {
      self: create(SelfStateSchema, {
        entityId: 1n,
        characterId: "c-1",
        name: "青锋",
        classId: "qmj",
        realmNode: 3,
        cultivation: self.cultivation === undefined ? undefined : { realmNode: 3, cultivation: BigInt(self.cultivation[0]), cultivationRequired: BigInt(self.cultivation[1]), cultivationFull: self.cultivationFull ?? false },
        position: { xMm: 5000, yMm: 6000 },
        lifeState: self.life ?? LifeState.ALIVE,
        respawnableAtUnixMs: BigInt(self.respawnableAt ?? 0),
        hp: 80n,
        hpMax: 100n,
        mp: 40n,
        mpMax: 50n,
        shieldTotal: 7n,
        inSafeZone: self.safe ?? false,
        inCombat: self.combatUntil !== undefined,
        leavesCombatAtUnixMs: BigInt(self.combatUntil ?? 0),
        respawnPointNameKey: self.pointKey ?? "",
        recallReadyAtUnixMs: BigInt(self.recallReadyAt ?? 0),
        effects: [
          create(EffectStateSchema, { instanceId: 9n, targetEntityId: 1n, statusId: "sword_qi", stacks: 3 }),
          ...(self.effects ?? []).map((e, i) => create(EffectStateSchema, { instanceId: BigInt(20 + i), targetEntityId: 1n, statusId: e.statusId, stacks: 1, expiresAtUnixMs: BigInt(e.expiresAt) })),
        ],
      }),
    }),
    0,
  );
  return store.get();
}

const AT = { x: 5, y: 6 };

describe("网络四态（UI-HUD-009）：连接状态与延迟", () => {
  const WEAK = 300;
  const cases: readonly [ConnectionStatus, number | undefined, NetLevel][] = [
    ["online", undefined, "ok"],
    ["online", 40, "ok"],
    ["online", WEAK - 1, "ok"],
    ["online", WEAK, "weak"],
    ["online", 900, "weak"],
    ["connecting", undefined, "reconnecting"],
    ["handshaking", undefined, "reconnecting"],
    ["reconnecting", undefined, "reconnecting"],
    ["idle", undefined, "down"],
    ["closed", undefined, "down"],
    ["gave-up", undefined, "down"],
    ["session-lost", undefined, "down"],
    ["upgrade-required", undefined, "down"],
  ];
  it.each(cases)("%s rtt=%s → %s", (status, rtt, level) => {
    expect(netLevelOf(status, rtt, WEAK)).toBe(level);
  });

  it("readNet：延迟、重连次数、手动重试与顶号原因都来自连接状态", () => {
    expect(readNet({ status: "online", attempt: 0, rttMs: 42 }, WEAK)).toEqual({
      level: "ok",
      link: { rttMs: 42, attempt: 0, lost: null, canRetry: false, newBuild: false },
    });
    expect(readNet({ status: "reconnecting", attempt: 2 }, WEAK)).toMatchObject({ level: "reconnecting", link: { rttMs: null, attempt: 2 } });
    expect(readNet({ status: "gave-up", attempt: 4 }, WEAK)).toMatchObject({ level: "down", link: { canRetry: true, lost: null } });
    expect(readNet({ status: "session-lost", attempt: 0, errorCode: ErrorCode.AUTH_SESSION_REVOKED }, WEAK)).toMatchObject({
      level: "down",
      link: { lost: "taken-over", canRetry: false },
    });
    expect(readNet({ status: "session-lost", attempt: 0, errorCode: ErrorCode.AUTH_SESSION_INVALID }, WEAK).link.lost).toBe("session-ended");
    expect(readNet({ status: "session-lost", attempt: 0, errorCode: ErrorCode.CHARACTER_LEASE_HELD }, WEAK).link.lost).toBe("other-window");
    expect(readNet({ status: "online", attempt: 0, newBuild: true }, WEAK).link.newBuild).toBe(true);
  });
});

describe("readHudView：死亡复活界面（UI-HUD-006）", () => {
  const DIED_AT = 1_000_000;
  const dead = (life: LifeState, respawnableAt: number) =>
    world([], { life, respawnableAt });
  const ext = (serverUnixMs: number, respawn = { pending: false, failure: null as string | null }) => ({
    link: IDLE_LINK,
    respawn,
    serverUnixMs,
  });

  it("活着时 death 为空", () => {
    expect(readHudView(world([]), null, AT, "ok", ext(DIED_AT)).death).toBeNull();
  });

  it("倒下后按服务端的可复活时刻倒计时，向上取整到秒；未到时不放行", () => {
    const state = dead(LifeState.RESPAWNABLE, DIED_AT + 2500);
    expect(readHudView(state, null, AT, "ok", ext(DIED_AT)).death).toEqual({ remainingSec: 3, canRespawn: false, pending: false, failure: null, pointNameKey: "", killer: null });
    expect(readHudView(state, null, AT, "ok", ext(DIED_AT + 2000)).death?.remainingSec).toBe(1);
  });

  it("到时且状态为可复活才放行；濒死锁定中即使到时也不放行", () => {
    expect(readHudView(dead(LifeState.RESPAWNABLE, DIED_AT), null, AT, "ok", ext(DIED_AT + 1)).death).toMatchObject({ remainingSec: 0, canRespawn: true });
    expect(readHudView(dead(LifeState.DYING_LOCKED, DIED_AT), null, AT, "ok", ext(DIED_AT + 1)).death).toMatchObject({ remainingSec: 0, canRespawn: false });
  });

  it("等待与失败原因由复活控制器给出，原样带进视图", () => {
    const state = dead(LifeState.RESPAWNABLE, DIED_AT);
    expect(readHudView(state, null, AT, "ok", ext(DIED_AT, { pending: true, failure: null })).death?.pending).toBe(true);
    expect(readHudView(state, null, AT, "ok", ext(DIED_AT, { pending: false, failure: "还不能复活" })).death?.failure).toBe("还不能复活");
  });

  it("复活点名称文案键取服务端下发值（ISS-157），不在客户端写死", () => {
    const state = world([], { life: LifeState.RESPAWNABLE, pointKey: "loc.respawn_point.respawn_qh.name" });
    expect(readHudView(state, null, AT, "ok", ext(DIED_AT)).death?.pointNameKey).toBe("loc.respawn_point.respawn_qh.name");
  });

  it("服务端没给可复活时刻（0）时只看状态", () => {
    expect(readHudView(dead(LifeState.RESPAWNABLE, 0), null, AT, "ok", ext(DIED_AT)).death).toMatchObject({ remainingSec: 0, canRespawn: true });
  });
});

describe("重连成功后界面与新快照一致（P1-C12）", () => {
  it("同一个状态层收到重连后的新快照：生命、灵力、冷却、位置整体换成快照里的值，旧的死亡状态消失", () => {
    const store = createWorldStore(TEST_PARAMS);
    store.applyEnvelope(
      snapshotEnvelope(100, [], {
        self: create(SelfStateSchema, {
          entityId: 1n,
          name: "青锋",
          lifeState: LifeState.RESPAWNABLE,
          respawnableAtUnixMs: 999_000n,
          hp: 0n,
          hpMax: 100n,
          mp: 3n,
          mpMax: 50n,
          cooldowns: [{ skillId: "skl_a", readyAtUnixMs: 1_001_000n, totalMs: 3000 }],
        }),
      }),
      0,
    );
    expect(readHudView(store.get(), null, AT, "ok").death).not.toBeNull();
    store.applyEnvelope(
      snapshotEnvelope(500, [], {
        reason: SnapshotReason.RESUME,
        self: create(SelfStateSchema, {
          entityId: 1n,
          name: "青锋",
          lifeState: LifeState.ALIVE,
          hp: 66n,
          hpMax: 100n,
          mp: 21n,
          mpMax: 50n,
          cooldowns: [{ skillId: "skl_a", readyAtUnixMs: 1_009_000n, totalMs: 3000 }],
        }),
      }),
      10,
    );
    const view = readHudView(store.get(), null, AT, "ok");
    expect(view.self).toMatchObject({ hp: 66, mp: 21, alive: true });
    expect(view.death).toBeNull();
    expect(store.get().self?.cooldowns.get("skl_a")).toEqual({ readyAtUnixMs: 1_009_000, totalMs: 3000 });
  });
});

describe("readHudView：自身状态", () => {
  it("生命、灵力、境界节点、护盾、安全区与状态都取自状态层", () => {
    const view = readHudView(world([], { safe: true }), null, AT, "ok");
    expect(view.phase).toBe("ready");
    expect(view.self).toEqual({
      name: "青锋",
      classId: "qmj",
      realmNode: 3,
      hp: 80,
      hpMax: 100,
      mp: 40,
      mpMax: 50,
      shield: 7,
      alive: true,
      inSafeZone: true,
      statuses: [{ statusId: "sword_qi", stacks: 3 }],
    });
  });

  it("修为（经验条，DEC-2026-167）：取服务端下发的当前与所需；没有下发为空", () => {
    expect(readHudView(world([], { cultivation: [376, 1000] }), null, AT, "ok").exp).toEqual({ current: 376, required: 1000, full: false });
    expect(readHudView(world([]), null, AT, "ok").exp).toBeNull();
  });

  it("修为已满（P2-B09c）：经验条的“已满”取服务端 cultivation_full，不自己比较当前与所需", () => {
    expect(readHudView(world([], { cultivation: [3500, 3500], cultivationFull: true }), null, AT, "ok").exp).toEqual({ current: 3500, required: 3500, full: true });
    expect(readHudView(world([], { cultivation: [3500, 3500], cultivationFull: false }), null, AT, "ok").exp?.full).toBe(false);
  });

  it("地图 ID 随展示数据给出（小地图上方的地图名）", () => {
    expect(readHudView(world([]), null, AT, "ok").mapId).toBe("map_qh");
  });

  it("倒下后 alive 为 false", () => {
    const view = readHudView(world([], { life: LifeState.DEATH_COMMITTED }), null, AT, "ok");
    expect(view.self?.alive).toBe(false);
    expect(view.canCycle).toBe(false);
  });

  it("没有快照：连接正常是加载中，断开是错误", () => {
    const empty = createWorldStore(TEST_PARAMS).get();
    expect(readHudView(empty, null, AT, "ok").phase).toBe("loading");
    expect(readHudView(empty, null, AT, "reconnecting").phase).toBe("loading");
    expect(readHudView(empty, null, AT, "down").phase).toBe("error");
    expect(readHudView(empty, null, AT, "ok").self).toBeNull();
  });
});

describe("readHudView：目标框", () => {
  it("显示名称（模板）、生命、护盾、状态与距离（米，一位小数）", () => {
    const state = world([entity(7n, 8000, 10000, { shield: 4n })]);
    const view = readHudView(state, 7n, AT, "ok");
    expect(view.target).toEqual({
      id: "7",
      kind: "monster",
      name: "",
      templateId: "m101",
      artId: "MON_M101_DEFAULT_ART_V001",
      classId: "",
      hp: 60,
      hpMax: 100,
      shield: 4,
      distanceM: 5,
      statuses: [{ statusId: "flaw", stacks: 2 }],
      rank: null,
      affixNameKey: "",
      returning: false,
    });
  });

  it("同一状态有多份（如区域减速与技能减速按来源分开保留，后端 202f6408）：只显示一个图标，层数取最大", () => {
    const slowed = create(EntityAppearanceSchema, {
      ...entity(7n, 8000, 10000),
      effects: [
        create(EffectStateSchema, { instanceId: 5n, targetEntityId: 7n, statusId: "slow", stacks: 1 }),
        create(EffectStateSchema, { instanceId: 6n, targetEntityId: 7n, statusId: "flaw", stacks: 2 }),
        create(EffectStateSchema, { instanceId: 8n, targetEntityId: 7n, statusId: "slow", stacks: 3 }),
      ],
    });
    const statuses = readHudView(world([slowed]), 7n, AT, "ok").target?.statuses ?? [];
    expect(statuses.filter((s) => s.statusId === "slow")).toEqual([{ statusId: "slow", stacks: 3 }]);
    expect(statuses).toHaveLength(2);
  });

  it("怪物回位中（EntityFlag.RETURNING）：目标框标“回位中”", () => {
    const state = world([create(EntityAppearanceSchema, { ...entity(7n, 8000, 10000), flags: [EntityFlag.RETURNING] })]);
    expect(readHudView(state, 7n, AT, "ok").target?.returning).toBe(true);
  });

  it("怪物层级取服务端下发的 rank（DEC-2026-124③）：三种普通归为“普通”，玩家与木桩没有层级", () => {
    const state = world([
      entity(7n, 8000, 6000, { rank: MonsterRank.ELITE }),
      entity(6n, 8000, 6000, { rank: MonsterRank.NORMAL_HEAVY }),
      entity(9n, 7000, 6000, { kind: EntityKind.DUMMY, templateId: "" }),
    ]);
    expect(readHudView(state, 7n, AT, "ok").target?.rank).toBe("elite");
    expect(readHudView(state, 6n, AT, "ok").target?.rank).toBe("normal");
    expect(readHudView(state, 9n, AT, "ok").target?.rank).toBeNull();
  });

  it("距离保留一位小数", () => {
    const view = readHudView(world([entity(7n, 5000, 7234)]), 7n, AT, "ok");
    expect(view.target?.distanceM).toBe(1.2);
  });

  it("目标死亡、离开视野或没有选中时清空", () => {
    expect(readHudView(world([entity(7n, 8000, 6000, { life: LifeState.DEATH_COMMITTED })]), 7n, AT, "ok").target).toBeNull();
    expect(readHudView(world([]), 7n, AT, "ok").target).toBeNull();
    expect(readHudView(world([entity(7n, 8000, 6000)]), null, AT, "ok").target).toBeNull();
  });

  it("玩家与木桩的种类与名字", () => {
    const state = world([entity(8n, 6000, 6000, { kind: EntityKind.PLAYER, name: "乙", templateId: "" }), entity(9n, 7000, 6000, { kind: EntityKind.DUMMY, templateId: "" })]);
    expect(readHudView(state, 8n, AT, "ok").target).toMatchObject({ kind: "player", name: "乙" });
    expect(readHudView(state, 9n, AT, "ok").target).toMatchObject({ kind: "dummy" });
  });
});

describe("readHudView：小地图点与目标切换", () => {
  it("点只含活着的可见实体，木桩算怪物，位置保留一位小数", () => {
    const state = world([
      entity(7n, 8000, 6050),
      entity(8n, 6000, 6000, { kind: EntityKind.PLAYER, templateId: "" }),
      entity(9n, 7000, 6000, { kind: EntityKind.DUMMY, templateId: "" }),
      entity(10n, 9000, 6000, { life: LifeState.DEATH_COMMITTED }),
    ]);
    const view = readHudView(state, null, { x: 5.04, y: 6.06 }, "ok");
    expect(view.selfPos).toEqual({ x: 5, y: 6.1 });
    expect(view.dots).toEqual(
      expect.arrayContaining([
        { x: 8, y: 6.1, kind: "monster" },
        { x: 6, y: 6, kind: "player" },
        { x: 7, y: 6, kind: "monster" },
      ]),
    );
    expect(view.dots).toHaveLength(3);
  });

  it("候选只含活着的怪物与木桩；玩家不参与轮换", () => {
    const state = world([
      entity(7n, 8000, 6000),
      entity(8n, 6000, 6000, { kind: EntityKind.PLAYER, templateId: "" }),
      entity(9n, 7000, 6000, { kind: EntityKind.DUMMY, templateId: "" }),
      entity(10n, 9000, 6000, { life: LifeState.DEATH_COMMITTED }),
    ]);
    expect(
      cycleCandidates(state)
        .map((c) => c.id)
        .sort(),
    ).toEqual([7n, 9n]);
    expect(readHudView(state, null, AT, "ok").canCycle).toBe(true);
    expect(readHudView(world([entity(8n, 6000, 6000, { kind: EntityKind.PLAYER })]), null, AT, "ok").canCycle).toBe(false);
  });
});

describe("NPC（P2-C14）：不进目标框、不参与目标切换", () => {
  const npc = (id: bigint, xMm: number): EntityAppearance => {
    const e = entity(id, xMm, 6000, { kind: EntityKind.NPC, templateId: "" });
    return { ...e, hp: 0n, hpMax: 0n, npcId: "npc_fx_merchant" };
  };

  it("Tab 候选跳过 NPC；视野里只有 NPC 时不能切换", () => {
    const state = world([npc(20n, 5500), entity(7n, 8000, 6000)]);
    expect(cycleCandidates(state).map((c) => c.id)).toEqual([7n]);
    expect(pickCycleTarget(state, AT, null)).toBe(7n);
    expect(readHudView(world([npc(20n, 5500)]), null, AT, "ok").canCycle).toBe(false);
  });

  it("目标框不显示 NPC", () => {
    expect(readHudView(world([npc(20n, 5500)]), 20n, AT, "ok").target).toBeNull();
  });
});

describe("pickCycleTarget", () => {
  const state = () =>
    world([
      entity(7n, 8000, 6000), // 3 米
      entity(9n, 6000, 6000, { kind: EntityKind.DUMMY, templateId: "" }), // 1 米
      entity(8n, 5500, 6000, { kind: EntityKind.PLAYER, templateId: "" }), // 玩家不参与
      entity(10n, 15000, 6000), // 10 米
    ]);

  it("按离自己的距离由近到远轮换，到头回到最近，玩家不参与", () => {
    const s = state();
    expect(pickCycleTarget(s, AT, null)).toBe(9n);
    expect(pickCycleTarget(s, AT, 9n)).toBe(7n);
    expect(pickCycleTarget(s, AT, 7n)).toBe(10n);
    expect(pickCycleTarget(s, AT, 10n)).toBe(9n);
  });

  it("当前选中的是玩家时从最近的怪开始", () => {
    expect(pickCycleTarget(state(), AT, 8n)).toBe(9n);
  });

  it("没有可选目标返回 null", () => {
    expect(pickCycleTarget(world([]), AT, null)).toBeNull();
  });
});

describe("mapShapeOf", () => {
  it("取烘焙地图的尺寸与安全区（毫米换成米）", () => {
    const bake = parseBakedMap(readSampleJson("expected.bake.json"));
    const shape = mapShapeOf(bake, false);
    expect(shape.widthM).toBe(bake.widthMm / 1000);
    expect(shape.heightM).toBe(bake.heightMm / 1000);
    expect(shape.safeZones).toHaveLength(bake.safeZones.length);
    expect(shape.safeZones.length).toBeGreaterThan(0);
    const first = bake.safeZones[0]?.shape;
    const out = shape.safeZones[0];
    if (first?.kind === "circle") expect(out).toEqual({ kind: "circle", x: first.xMm / 1000, y: first.yMm / 1000, r: first.radiusMm / 1000 });
    else if (first?.kind === "polygon") expect(out).toEqual({ kind: "polygon", points: first.pointsMm.map(([x, y]) => [x / 1000, y / 1000]) });
  });

  it("刷怪池来自烘焙产物的刷怪圆（不在客户端写死坐标）；只在 dev/test 的练功点只在开发构建标出", () => {
    const raw = readSampleJson("expected.bake.json") as { spawn_circles: Record<string, unknown>[] };
    const first = raw.spawn_circles[0] ?? {};
    const bake = parseBakedMap({ ...raw, spawn_circles: [first, { ...first, id: "pool_train", x_mm: 3000, y_mm: 4000, radius_mm: 2000, dev_only: true }] });
    const c = bake.spawnCircles[0]?.shape;
    if (c?.kind !== "circle") throw new Error("sample pool is not a circle");
    expect(mapShapeOf(bake, false).spawnAreas).toEqual([{ x: c.xMm / 1000, y: c.yMm / 1000, r: c.radiusMm / 1000 }]);
    expect(mapShapeOf(bake, true).spawnAreas).toEqual([
      { x: c.xMm / 1000, y: c.yMm / 1000, r: c.radiusMm / 1000 },
      { x: 3, y: 4, r: 2 },
    ]);
  });

  // ISS-305④（1e41ab8a）起普通带是一个个半径 1 米的固定刷怪点，画在小地图上只是一片散点，看不出区域：
  // 半径小于配置下限的刷怪圆不画（练功点半径 3 米照画）。
  it("半径小于下限的刷怪点不画成区域", () => {
    const raw = readSampleJson("expected.bake.json") as { spawn_circles: Record<string, unknown>[] };
    const first = raw.spawn_circles[0] ?? {};
    const bake = parseBakedMap({ ...raw, spawn_circles: [{ ...first, id: "sp_a_01", x_mm: 5000, y_mm: 5000, radius_mm: 1000 }, { ...first, id: "pool_train", x_mm: 3000, y_mm: 4000, radius_mm: 3000 }] });
    expect(mapShapeOf(bake, false).spawnAreas).toEqual([{ x: 3, y: 4, r: 3 }]);
  });

  it("地形底图取烘焙产物的地表材质层（默认材质、区域、路线，毫米换成米），不新增协议", () => {
    const bake = parseBakedMap(readSampleJson("expected.bake.json"));
    const ground = {
      defaultMaterial: "grass",
      areas: [{ material: "stone", pointsMm: [[0, 0], [4000, 0], [4000, 2000]] as const }],
      paths: [{ material: "dirt", pointsMm: [[1000, 1000], [9000, 1000]] as const, widthMm: 3000 }],
    };
    const shape = mapShapeOf({ ...bake, ground }, false);
    expect(shape.ground).toEqual({
      defaultMaterial: "grass",
      areas: [{ material: "stone", points: [[0, 0], [4, 0], [4, 2]] }],
      paths: [{ material: "dirt", points: [[1, 1], [9, 1]], width: 3 }],
    });
  });

  it("阻挡轮廓取烘焙产物的阻挡边（逆时针多边形，换成米）", () => {
    const bake = parseBakedMap(readSampleJson("expected.bake.json"));
    expect(bake.blockers.length).toBeGreaterThan(0);
    const shape = mapShapeOf(bake, false);
    expect(shape.blockers).toHaveLength(bake.blockers.length);
    const edges = bake.blockers[0]?.edges ?? [];
    expect(shape.blockers[0]).toEqual(edges.map(([x, y]) => [x / 1000, y / 1000]));
  });
});

describe("小地图朝向", () => {
  it("自身朝向取本地预测的朝向（实时），没有时退回权威朝向", () => {
    const state = createWorldStore(TEST_PARAMS);
    state.applyEnvelope(snapshotEnvelope(100, []), 0);
    expect(readHudView(state.get(), null, { x: 5, y: 6, facingMdeg: 45000 }, "ok").selfFacingMdeg).toBe(45000);
    expect(readHudView(state.get(), null, { x: 5, y: 6 }, "ok").selfFacingMdeg).toBe(90000);
  });
});

describe("readHudView：回城条（P2-C10）", () => {
  it("回城冷却未到：按本地时刻给 HUD；不给本地时刻或服务端时刻未知时为空", () => {
    const state = world([], { recallReadyAt: 1_020_000 });
    const base = { link: IDLE_LINK, respawn: { pending: false, failure: null }, serverUnixMs: 1_000_000 };
    expect(readHudView(state, null, AT, "ok", { ...base, localNowMs: 5_000 }).recall).toEqual({ state: "cooldown", cooldownEndsAtMs: 25_000 });
    expect(readHudView(state, null, AT, "ok", base).recall).toBeNull();
    expect(readHudView(state, null, AT, "ok", { ...base, serverUnixMs: null, localNowMs: 5_000 }).recall).toBeNull();
  });
});

describe("readHudView：失控提示（P2-A02 接线）", () => {
  const base = { link: IDLE_LINK, respawn: { pending: false, failure: null }, serverUnixMs: 1_000_000 };
  it("自己身上最重的控制与剩余时间（服务端时刻算）；没有控制为 null", () => {
    expect(readHudView(world([], { effects: [{ statusId: "stun", expiresAt: 1_002_000 }] }), null, AT, "ok", base).control).toEqual({ statusId: "stun", kind: "hard", remainingMs: 2000 });
    expect(readHudView(world([]), null, AT, "ok", base).control).toBeNull();
  });
  it("倒下时不显示失控提示（死亡画面优先）", () => {
    const state = world([], { life: LifeState.RESPAWNABLE, effects: [{ statusId: "stun", expiresAt: 1_002_000 }] });
    expect(readHudView(state, null, AT, "ok", base).control).toBeNull();
  });
  it("会话给了带最短显示时长的提示就用它（状态已撤掉仍显示）", () => {
    const lingering = { statusId: "stun", kind: "hard" as const, remainingMs: 0 };
    expect(readHudView(world([]), null, AT, "ok", { ...base, control: lingering }).control).toEqual(lingering);
  });
});

describe("死亡画面的击杀者", () => {
  it("自己记下的击杀者原样带到死亡数据（种类换成目标框的叫法）；没有时为 null", () => {
    const base = world([], { life: LifeState.RESPAWNABLE });
    const self = base.self;
    if (self === null) throw new Error("self");
    const killed = { ...base, self: { ...self, killer: { kind: EntityKind.MONSTER, name: "", templateId: "m101" } } };
    const at = { link: IDLE_LINK, respawn: { pending: false, failure: null }, serverUnixMs: 0 };
    expect(readHudView(killed, null, { x: 0, y: 0 }, "ok", at).death?.killer).toEqual({ kind: "monster", name: "", templateId: "m101" });
    expect(readHudView(base, null, { x: 0, y: 0 }, "ok", at).death?.killer).toBeNull();
  });
});

describe("死亡画面的复活点名称（总指挥 2026-12-25：每张图的复活点都有名字）", () => {
  // 自己在 (5 米, 6 米)；两个有名字的复活点，近的那个是“泽畔寨”。
  const points = [
    { xMm: 90000, yMm: 90000, nameKey: "loc.world.respawn.respawn_sh" },
    { xMm: 6000, yMm: 7000, nameKey: "loc.world.respawn.respawn_bs" },
    { xMm: 5000, yMm: 6000, nameKey: null },
  ];
  const at = (respawnPoints?: typeof points) => ({ link: IDLE_LINK, respawn: { pending: false, failure: null }, serverUnixMs: 0, ...(respawnPoints === undefined ? {} : { respawnPoints }) });
  it("服务端给了名称键就用服务端的", () => {
    const state = world([], { life: LifeState.RESPAWNABLE, pointKey: "loc.world.respawn.respawn_cy" });
    expect(readHudView(state, null, { x: 0, y: 0 }, "ok", at(points)).death?.pointNameKey).toBe("loc.world.respawn.respawn_cy");
  });
  it("服务端没给时取当前地图离自己最近的有名字的复活点", () => {
    const state = world([], { life: LifeState.RESPAWNABLE });
    expect(readHudView(state, null, { x: 0, y: 0 }, "ok", at(points)).death?.pointNameKey).toBe("loc.world.respawn.respawn_bs");
  });
  it("地图也没有带名字的复活点时为空（界面退回“就近复活点”）", () => {
    const state = world([], { life: LifeState.RESPAWNABLE });
    expect(readHudView(state, null, { x: 0, y: 0 }, "ok", at([{ xMm: 0, yMm: 0, nameKey: null }])).death?.pointNameKey).toBe("");
    expect(readHudView(state, null, { x: 0, y: 0 }, "ok", at()).death?.pointNameKey).toBe("");
  });
});

describe("预警与关键提示（UI-HUD-005）", () => {
  const base = { link: IDLE_LINK, respawn: { pending: false, failure: null }, serverUnixMs: 0 };
  it("会话给的危险提示原样进 HUD；不给为 null", () => {
    const state = world([]);
    expect(readHudView(state, null, { x: 0, y: 0 }, "ok", { ...base, danger: { kind: "area", remainingMs: 700 } }).danger).toEqual({ kind: "area", remainingMs: 700 });
    expect(readHudView(state, null, { x: 0, y: 0 }, "ok", base).danger).toBeNull();
  });
  it("死亡时不提示", () => {
    const state = world([], { life: LifeState.RESPAWNABLE });
    expect(readHudView(state, null, { x: 0, y: 0 }, "ok", { ...base, danger: { kind: "area", remainingMs: 700 } }).danger).toBeNull();
  });
});

// P2-S07f：战斗中给出剩余秒数（服务端脱战时刻减当前服务端时刻，向上取整，不小于 0）；不在战斗中不给。
describe("readHudView：战斗状态", () => {
  const extras = (now: number) => ({ link: { state: "ok" }, respawn: { phase: "idle" }, serverUnixMs: now }) as unknown as Parameters<typeof readHudView>[4];
  it("战斗中：剩余秒数向上取整；时刻已过为 0", () => {
    expect(readHudView(world([], { combatUntil: 10_000 }), null, AT, "ok", extras(4_200)).self?.combat).toEqual({ leavesInS: 6 });
    expect(readHudView(world([], { combatUntil: 10_000 }), null, AT, "ok", extras(12_000)).self?.combat).toEqual({ leavesInS: 0 });
  });
  it("不在战斗中：没有 combat", () => {
    expect(readHudView(world([]), null, AT, "ok", extras(4_200)).self?.combat).toBeUndefined();
  });
});

// P2-C15 首领条（A11，总指挥 2026-12-26）：不跟着选中目标走。附近首领战斗中（S07g 的 IN_COMBAT 标记）、本人在显示范围内
// 或对它有贡献时一直显示，切换目标不消失，脱战（标记清掉：回位或死亡）或离开范围才隐藏。
describe("readHudView：首领条", () => {
  const extras = { link: { state: "ok" }, respawn: { phase: "idle" }, serverUnixMs: 0 } as unknown as Parameters<typeof readHudView>[4];
  const boss = (id: bigint, xMm: number, hp: bigint, extra: Partial<EntityAppearance> = {}) =>
    create(EntityAppearanceSchema, { ...appearance(id, xMm, 0), rank: MonsterRank.REGION_BOSS, hp, hpMax: 1000n, flags: [EntityFlag.IN_COMBAT], phaseThresholdsBps: [7000, 3500], phaseIndex: 1, ...extra });
  const at = (...bosses: EntityAppearance[]) => world(bosses);
  const bar = (state: ReturnType<typeof world>, selected: bigint | null = null) => readHudView(state, selected, AT, "ok", extras).bossBar;

  it("战斗中且在范围内：显示，不要求选中；满血但已开战（第一下之前）也显示；没有战斗中标记不显示", () => {
    expect(bar(at(boss(77n, 10_000, 800n)))).toMatchObject({ id: "77", hp: 800, hpMax: 1000 });
    expect(bar(at(boss(77n, 10_000, 1000n)))).not.toBeNull();
    expect(bar(at(boss(77n, 10_000, 800n, { flags: [] })))).toBeNull();
  });

  it("切换到别的目标仍显示", () => {
    const state = world([boss(77n, 10_000, 800n), appearance(5n, 2000, 0)]);
    expect(bar(state, 5n)?.id).toBe("77");
  });

  it("回位（标记清掉）或死亡：隐藏", () => {
    expect(bar(at(boss(77n, 10_000, 800n, { flags: [EntityFlag.RETURNING] })))).toBeNull();
    expect(bar(at(boss(77n, 10_000, 0n, { lifeState: LifeState.DEATH_COMPUTED })))).toBeNull();
  });

  it("超出显示范围：隐藏；但对它有贡献时照样显示", () => {
    const far = at(boss(77n, (BOSS_BAR_RANGE_M + 5) * 1000, 800n));
    expect(bar(far)).toBeNull();
    const withShare = { ...far, contribution: { monsterEntityId: 77n, eligible: false, contributionBps: 120, thresholdBps: 300 } };
    expect(bar(withShare)?.boss.contribution).toEqual({ bps: 120, thresholdBps: 300, eligible: false });
  });

  it("阶段取外观的当前阶段与血线（阶段数 = 血线数 + 1），阶段事件后跟着变；施放来自服务端", () => {
    const a = boss(77n, 5_000, 800n, { casting: create(CastStartedSchema, { casterEntityId: 77n, skillId: "fox_king_slam" }) });
    expect(bar(at(a))?.boss).toMatchObject({ phaseIndex: 1, phaseCount: 3, thresholdsBps: [7000, 3500], castingSkillId: "fox_king_slam" });
    expect(bar(at(boss(77n, 5_000, 800n, { phaseIndex: 2 })))?.boss.phaseIndex).toBe(2);
  });

  it("没有阶段的首领：不写阶段、没有刻度", () => {
    expect(bar(at(boss(77n, 5_000, 800n, { phaseThresholdsBps: [], phaseIndex: 0 })))?.boss).toMatchObject({ phaseIndex: null, phaseCount: null, thresholdsBps: [] });
  });

  it("几只首领时优先有贡献的，否则最近的", () => {
    const state = at(boss(77n, 20_000, 800n), boss(78n, 5_000, 900n));
    expect(bar(state)?.id).toBe("78");
    expect(bar({ ...state, contribution: { monsterEntityId: 77n, eligible: true, contributionBps: 500, thresholdBps: 300 } })?.id).toBe("77");
  });

  it("普通怪战斗中不出首领条", () => {
    expect(bar(world([create(EntityAppearanceSchema, { ...appearance(9n, 3000, 0), hp: 10n, flags: [EntityFlag.IN_COMBAT] })]))).toBeNull();
  });
});

// 小地图任务点（总指挥 2026-12-26）：与世界里的交互点光圈同一份数据（interactPointsOf），换成米。
describe("readHudView：小地图任务点", () => {
  const extras = { link: { state: "ok" }, respawn: { phase: "idle" }, serverUnixMs: 0 } as unknown as Parameters<typeof readHudView>[4];
  it("进行中未完成的交互点：给米制位置；没有时为空", () => {
    const base = world([]);
    expect(readHudView(base, null, AT, "ok", extras).questPoints).toEqual([]);
    const objective = create(QuestObjectiveSchema, { objectiveId: "a", interactMarkerId: "mk_a", targetMapId: base.mapId, targetPosition: { xMm: 57_000, yMm: 120_500 } });
    const quests = [create(QuestTrackSchema, { questId: "mq102", state: QuestState.ACTIVE, objectives: [objective] })];
    const state = { ...base, self: { ...base.self!, quests } };
    expect(readHudView(state, null, AT, "ok", extras).questPoints).toEqual([{ x: 57, y: 120.5 }]);
  });
});

// P2-S07g：状态分类决定有害与否（控制、定身、击退、行为限制、减速、禁疗、持续伤害、印记、属性减益为有害）。
describe("readHudView：状态的有害标记", () => {
  it("有害分类带 harmful，增益与未知分类不带", () => {
    const fx = (statusId: string, category: StatusCategory) => create(EffectStateSchema, { statusId, stacks: 1, category, targetEntityId: 7n });
    const target = create(EntityAppearanceSchema, { ...appearance(7n, 6000, 6000), effects: [fx("atk_down", StatusCategory.STAT_DEBUFF), fx("buff_stat", StatusCategory.BUFF_STAT), fx("x", StatusCategory.UNSPECIFIED)] });
    const statuses = readHudView(world([target]), 7n, AT, "ok").target?.statuses ?? [];
    expect(statuses.find((x) => x.statusId === "atk_down")?.harmful).toBe(true);
    expect(statuses.find((x) => x.statusId === "buff_stat")?.harmful).toBeUndefined();
    expect(statuses.find((x) => x.statusId === "x")?.harmful).toBeUndefined();
  });
});

// 总指挥 2026-12-29（C14 状态图标）：有时限的状态带剩余时间（剩余秒数与剩余比例，画转圈遮罩与角标）；
// 无时限（到期时刻为 0，如地形减速“在区域内一直生效”）不带。分类随状态带出，提示框写效果类别。
describe("readHudView：状态的剩余时间与分类", () => {
  const NOW = 2_000_000;
  const ext = { link: IDLE_LINK, respawn: { pending: false, failure: null }, serverUnixMs: NOW };
  const fx = (instanceId: bigint, statusId: string, expiresAtUnixMs: number, durationMs: number, category = StatusCategory.SLOW) =>
    create(EffectStateSchema, { instanceId, statusId, stacks: 1, category, targetEntityId: 7n, expiresAtUnixMs: BigInt(expiresAtUnixMs), durationMs });
  const statusesWith = (...effects: ReturnType<typeof fx>[]) => {
    const target = create(EntityAppearanceSchema, { ...appearance(7n, 6000, 6000), effects });
    return readHudView(world([target]), 7n, AT, "ok", ext).target?.statuses ?? [];
  };

  it("有时限：剩余秒数向上取整、剩余比例按总时长；分类带出", () => {
    expect(statusesWith(fx(1n, "slow", NOW + 4500, 10_000))).toEqual([{ statusId: "slow", stacks: 1, harmful: true, category: StatusCategory.SLOW, timer: { remainingS: 5, fraction: 0.45 } }]);
  });

  it("无时限（到期为 0）不带剩余时间；同一状态有一份无时限就按无时限显示", () => {
    expect(statusesWith(fx(1n, "slow", 0, 0))[0]?.timer).toBeUndefined();
    expect(statusesWith(fx(1n, "slow", NOW + 3000, 5000), fx(2n, "slow", 0, 0))[0]?.timer).toBeUndefined();
  });

  it("同一状态多份都有时限：取剩余最久的那份", () => {
    expect(statusesWith(fx(1n, "slow", NOW + 3000, 5000), fx(2n, "slow", NOW + 8000, 10_000))[0]?.timer).toEqual({ remainingS: 8, fraction: 0.8 });
  });

  it("服务端时刻未知：不带剩余时间", () => {
    const target = create(EntityAppearanceSchema, { ...appearance(7n, 6000, 6000), effects: [fx(1n, "slow", NOW + 3000, 5000)] });
    expect(readHudView(world([target]), 7n, AT, "ok").target?.statuses[0]?.timer).toBeUndefined();
  });
});

// 总指挥 2026-12-29：目标身上自己施加的效果边框加亮（看自己的持续伤害和兽印还在不在）。
// 来源是自己时 source_entity_id 就是自己的实体 ID（自己永远看得见，ISS-366 的“0 表示看不见”不影响）。
describe("readHudView：目标状态是不是自己施加的", () => {
  const fx = (instanceId: bigint, statusId: string, sourceEntityId: bigint) =>
    create(EffectStateSchema, { instanceId, statusId, stacks: 1, category: StatusCategory.DOT, targetEntityId: 7n, sourceEntityId });
  const targetStatuses = (...effects: ReturnType<typeof fx>[]) => {
    const target = create(EntityAppearanceSchema, { ...appearance(7n, 6000, 6000), effects });
    return readHudView(world([target]), 7n, AT, "ok").target?.statuses ?? [];
  };

  it("来源是自己：带 mine；别人或看不见（0）：不带", () => {
    const s = targetStatuses(fx(1n, "poison_dot", 1n), fx(2n, "mark", 9n), fx(3n, "slow", 0n));
    expect(s.find((x) => x.statusId === "poison_dot")?.mine).toBe(true);
    expect(s.find((x) => x.statusId === "mark")?.mine).toBeUndefined();
    expect(s.find((x) => x.statusId === "slow")?.mine).toBeUndefined();
  });

  it("同一状态多份里有一份是自己的就算自己的", () => {
    expect(targetStatuses(fx(1n, "poison_dot", 9n), fx(2n, "poison_dot", 1n))[0]?.mine).toBe(true);
  });

  it("自己身上的状态不标 mine", () => {
    const state = world([], { effects: [] });
    expect(readHudView(state, null, AT, "ok").self?.statuses.every((x) => x.mine === undefined)).toBe(true);
  });
});
