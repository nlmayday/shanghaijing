import { create } from "@bufbuild/protobuf";
import { describe, expect, it } from "vitest";
import { EntityKind } from "../gen/shj/v1/common_types_pb";
import { EffectStateSchema, LifeState } from "../gen/shj/v1/world_combat_pb";
import { EntityAppearanceSchema, MoveState, SelfStateSchema, type EntityAppearance } from "../gen/shj/v1/world_pb";
import { createWorldStore } from "../state/world";
import { snapshotEnvelope, TEST_PARAMS } from "../state/world/testing/fixtures";
import type { ConnectionStatus } from "../net/connection";
import { cycleCandidates, mapShapeOf, netLevelOf, pickCycleTarget, readHudView } from "./hud-source";
import { parseBakedMap } from "./predict/bake-map";
import { readSampleJson } from "./predict/testing";

interface Over {
  readonly kind?: EntityKind;
  readonly templateId?: string;
  readonly name?: string;
  readonly life?: LifeState;
  readonly hp?: bigint;
  readonly shield?: bigint;
}

function entity(id: bigint, xMm: number, yMm: number, over: Over = {}): EntityAppearance {
  return create(EntityAppearanceSchema, {
    ref: { entityId: id, kind: over.kind ?? EntityKind.MONSTER },
    name: over.name ?? "",
    templateId: over.templateId ?? "m101",
    move: { entityId: id, position: { xMm, yMm }, facing: { angleMdeg: 0 }, state: MoveState.IDLE, speedMmS: 0 },
    lifeState: over.life ?? LifeState.ALIVE,
    hp: over.hp ?? 60n,
    hpMax: 100n,
    shieldTotal: over.shield ?? 0n,
    effects: [create(EffectStateSchema, { instanceId: 5n, targetEntityId: id, statusId: "flaw", stacks: 2 })],
  });
}

function world(visible: readonly EntityAppearance[], self: { life?: LifeState; safe?: boolean } = {}) {
  const store = createWorldStore(TEST_PARAMS);
  store.applyEnvelope(
    snapshotEnvelope(100, visible, {
      self: create(SelfStateSchema, {
        entityId: 1n,
        characterId: "c-1",
        name: "青锋",
        realmNode: 3,
        position: { xMm: 5000, yMm: 6000 },
        lifeState: self.life ?? LifeState.ALIVE,
        hp: 80n,
        hpMax: 100n,
        mp: 40n,
        mpMax: 50n,
        shieldTotal: 7n,
        inSafeZone: self.safe ?? false,
        effects: [create(EffectStateSchema, { instanceId: 9n, targetEntityId: 1n, statusId: "sword_qi", stacks: 3 })],
      }),
    }),
    0,
  );
  return store.get();
}

const AT = { x: 5, y: 6 };

describe("网络三态：先按连接状态粗分", () => {
  const cases: readonly [ConnectionStatus, "ok" | "weak" | "down"][] = [
    ["online", "ok"],
    ["connecting", "weak"],
    ["handshaking", "weak"],
    ["reconnecting", "weak"],
    ["idle", "down"],
    ["closed", "down"],
    ["gave-up", "down"],
    ["session-lost", "down"],
    ["upgrade-required", "down"],
  ];
  it.each(cases)("%s → %s", (status, level) => {
    expect(netLevelOf(status)).toBe(level);
  });
});

describe("readHudView：自身状态", () => {
  it("生命、灵力、境界节点、护盾、安全区与状态都取自状态层", () => {
    const view = readHudView(world([], { safe: true }), null, AT, "ok");
    expect(view.phase).toBe("ready");
    expect(view.self).toEqual({
      name: "青锋",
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

  it("倒下后 alive 为 false", () => {
    const view = readHudView(world([], { life: LifeState.DEATH_COMMITTED }), null, AT, "ok");
    expect(view.self?.alive).toBe(false);
    expect(view.canCycle).toBe(false);
  });

  it("没有快照：连接正常是加载中，断开是错误", () => {
    const empty = createWorldStore(TEST_PARAMS).get();
    expect(readHudView(empty, null, AT, "ok").phase).toBe("loading");
    expect(readHudView(empty, null, AT, "weak").phase).toBe("loading");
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
      hp: 60,
      hpMax: 100,
      shield: 4,
      distanceM: 5,
      statuses: [{ statusId: "flaw", stacks: 2 }],
    });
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
    const shape = mapShapeOf(bake);
    expect(shape.widthM).toBe(bake.widthMm / 1000);
    expect(shape.heightM).toBe(bake.heightMm / 1000);
    expect(shape.safeZones).toHaveLength(bake.safeZones.length);
    expect(shape.safeZones.length).toBeGreaterThan(0);
    const first = bake.safeZones[0]?.shape;
    const out = shape.safeZones[0];
    if (first?.kind === "circle") expect(out).toEqual({ kind: "circle", x: first.xMm / 1000, y: first.yMm / 1000, r: first.radiusMm / 1000 });
    else if (first?.kind === "polygon") expect(out).toEqual({ kind: "polygon", points: first.pointsMm.map(([x, y]) => [x / 1000, y / 1000]) });
  });
});
