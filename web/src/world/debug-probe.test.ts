import { describe, expect, it } from "vitest";
import { EntityKind } from "../gen/shj/v1/common_types_pb";
import { CastStartedSchema, LifeState, ShapeKind } from "../gen/shj/v1/world_combat_pb";
import { create } from "@bufbuild/protobuf";
import { TutorialStepUpdateSchema } from "../gen/shj/v1/world_progress_pb";
import { createDebugProbe, type ProbeSource } from "./debug-probe";

// P1-C14：e2e 断言读页面上的只读调试对象（实体表、自身、连接、死亡 tick），不比截图。只在开发/devhost 构建里挂到 window。
function source(over: Partial<ProbeSource> = {}): ProbeSource {
  return {
    self: () => ({ entityId: 1n, name: "甲", position: { xMm: 5000, yMm: 6000 }, hp: 80, hpMax: 100, lifeState: LifeState.ALIVE }),
    entities: () =>
      new Map([
        [7n, { id: 7n, kind: EntityKind.MONSTER, name: "m101", templateId: "m101", position: { xMm: 9000, yMm: 6000 }, hp: 40, hpMax: 90, lifeState: LifeState.ALIVE }],
        [9n, { id: 9n, kind: EntityKind.PLAYER, name: "乙", templateId: "", position: { xMm: 12000, yMm: 6000 }, hp: 100, hpMax: 100, lifeState: LifeState.ALIVE }],
      ]),
    net: () => "online",
    ...over,
  };
}

describe("调试对象（只读）", () => {
  it("自身：位置（米）、生命、是否存活", () => {
    expect(createDebugProbe(source()).self()).toEqual({ id: "1", name: "甲", x: 5, y: 6, hp: 80, hpMax: 100, alive: true });
  });

  // e2e 用新号自己走完教学（总指挥 2026-12-26：用例不依赖共用号的历史状态）：读当前一步与世界标记的坐标（米）。
  it("教学：当前一步的编号、序号与世界标记坐标；没有教学时为 null", () => {
    const tutorial = create(TutorialStepUpdateSchema, {
      flowId: "tut_forced",
      step: { flowId: "tut_forced", stepId: "tut_forced_move", index: 1, total: 5, highlights: [{ target: { case: "move", value: {} } }, { target: { case: "world", value: { markerId: "lm_a", position: { xMm: 12500, yMm: 3000 } } } }] },
    });
    const withStep = source({ self: () => ({ entityId: 1n, name: "甲", position: { xMm: 0, yMm: 0 }, hp: 1, hpMax: 1, lifeState: LifeState.ALIVE, tutorial }) });
    expect(createDebugProbe(withStep).tutorial()).toEqual({ stepId: "tut_forced_move", index: 1, total: 5, markers: [{ id: "lm_a", x: 12.5, y: 3 }] });
    expect(createDebugProbe(source()).tutorial()).toBeNull();
  });

  it("世界坐标（米）换成页面坐标：给了换算就用，没给为 null", () => {
    const withScreen = source({ screenAt: (x, y) => ({ x: x * 10, y: y * 20 }) });
    expect(createDebugProbe(withScreen).screenAt(2, 3)).toEqual({ x: 20, y: 60 });
    expect(createDebugProbe(source()).screenAt(2, 3)).toBeNull();
  });

  it("实体表：ID 用字符串、位置换成米、种类与是否存活", () => {
    expect(createDebugProbe(source()).entities()).toEqual([
      { id: "7", kind: "monster", name: "m101", templateId: "m101", x: 9, y: 6, hp: 40, hpMax: 90, alive: true },
      { id: "9", kind: "player", name: "乙", templateId: "", x: 12, y: 6, hp: 100, hpMax: 100, alive: true },
    ]);
  });

  // P2-C16 第 13 步：e2e 要在精英抬手时知道扇形朝向与半径，侧移躲开；画在画布上，DOM 里读不到。
  it("施法中的实体：技能、重型标记、前摇与预警形状（米、度）；不在施法的不列", () => {
    const casting = create(CastStartedSchema, {
      skillId: "m104_cleave",
      heavy: true,
      windupMs: 1200,
      windupRemainingMs: 900,
      commitAtUnixMs: 5_000n,
      warning: { kind: ShapeKind.SECTOR, origin: { xMm: 9000, yMm: 6000 }, facing: { angleMdeg: 180_000 }, radiusMm: 5000, angleMdeg: 90_000 },
    });
    const entities = new Map([
      [7n, { id: 7n, kind: EntityKind.MONSTER, name: "m104", templateId: "m104", position: { xMm: 9000, yMm: 6000 }, hp: 40, hpMax: 90, lifeState: LifeState.ALIVE, casting }],
      [8n, { id: 8n, kind: EntityKind.MONSTER, name: "m101", templateId: "m101", position: { xMm: 1000, yMm: 6000 }, hp: 40, hpMax: 90, lifeState: LifeState.ALIVE, casting: null }],
    ]);
    expect(createDebugProbe(source({ entities: () => entities })).casts()).toEqual([
      { casterId: "7", templateId: "m104", skillId: "m104_cleave", anim: "", heavy: true, windupMs: 1200, windupRemainingMs: 900, commitAtUnixMs: 5000, shape: { kind: "SECTOR", x: 9, y: 6, facingDeg: 180, radiusM: 5, lengthM: 0, widthM: 0, angleDeg: 90 } },
    ]);
  });

  // 总指挥 2026-12-31：验 m208 三招播专用动作——施法带服务端给的动作名，另列精灵实际播了哪个动作（图集缺时的回退结果）。
  it("施法带出招动作名（CastStarted.anim）", () => {
    const casting = create(CastStartedSchema, { skillId: "w02_tide_m208", anim: "attack_tide" });
    const entities = new Map([[7n, { id: 7n, kind: EntityKind.MONSTER, name: "m208", templateId: "m208", position: { xMm: 9000, yMm: 6000 }, hp: 40, hpMax: 90, lifeState: LifeState.ALIVE, casting }]]);
    expect(createDebugProbe(source({ entities: () => entities })).casts()[0]).toMatchObject({ skillId: "w02_tide_m208", anim: "attack_tide" });
  });
  it("出招时精灵实际播的动作：来自动作记录，没接记录时为空", () => {
    const log = [{ resourceId: "MON_M208_DEFAULT_SPRITE_V001", wanted: "attack_tide", shown: "attack_tide", atMs: 5 }];
    expect(createDebugProbe(source({ castActions: () => log })).castActions()).toEqual(log);
    expect(createDebugProbe(source()).castActions()).toEqual([]);
  });

  it("记录实体死亡时的服务端 tick（两端比较“同一 tick 收到死亡”用）", () => {
    const p = createDebugProbe(source());
    p.recordDeath(7n, 1234);
    expect(p.deaths()).toEqual([{ id: "7", tick: 1234 }]);
  });

  // P2-C04：穿戴后面板变化量与对比预告一致的 e2e 读自己的属性原值（AttributesSync，键为服务端 StatID）。
  it("属性：自己的属性原值按 StatID 给出；没有自身时为空对象", () => {
    const stats = new Map([["ATK_MIN", 12], ["DEF", 3]]);
    expect(createDebugProbe(source({ self: () => ({ entityId: 1n, name: "甲", position: { xMm: 0, yMm: 0 }, hp: 1, hpMax: 1, lifeState: LifeState.ALIVE, stats }) })).stats()).toEqual({ ATK_MIN: 12, DEF: 3 });
    expect(createDebugProbe(source({ self: () => null })).stats()).toEqual({});
  });

  it("没有自身时 self 为 null；连接状态原样", () => {
    const p = createDebugProbe(source({ self: () => null }));
    expect(p.self()).toBeNull();
    expect(p.net()).toBe("online");
  });

  it("返回的是快照副本，外部改它不影响下一次读取", () => {
    const p = createDebugProbe(source());
    const list = p.entities() as unknown as { hp: number }[];
    (list[0] as { hp: number }).hp = 0;
    expect(p.entities()[0]?.hp).toBe(40);
  });
});

describe("位置纠正记录（P1-C14 第 6 步定位“被拉回”）", () => {
  it("纠正列表：tick、原因名、误差（米）、处理方式", async () => {
    const { CorrectionReason } = await import("../gen/shj/v1/world_pb");
    const p = createDebugProbe(
      source({
        corrections: () => [{ tick: 5, reason: CorrectionReason.BUDGET, errorMm: 2600, action: "snap", lastAcceptedSeq: 3, dropped: 1 }],
      }),
    );
    expect(p.corrections()).toEqual([{ tick: 5, reason: "BUDGET", errorM: 2.6, action: "snap", lastAcceptedSeq: 3 }]);
  });

  it("来源没给纠正时是空列表", () => {
    expect(createDebugProbe(source()).corrections()).toEqual([]);
  });

  it("本人受到的伤害：来源实体 ID、怪物种类、来源与本人坐标（米）、伤害与是否致死（第 13 步查谁打死的）", () => {
    const p = createDebugProbe(source());
    p.recordHit({ tick: 300, sourceId: 7n, targetId: 1n, hpDamage: 25, lethal: false });
    p.recordHit({ tick: 301, sourceId: 9n, targetId: 7n, hpDamage: 10, lethal: false });
    expect(p.hitsTaken()).toEqual([{ tick: 300, sourceId: "7", sourceKind: "monster", templateId: "m101", sourceX: 9, sourceY: 6, selfX: 5, selfY: 6, hpDamage: 25, lethal: false, skillId: "", effectId: "", damageType: "" }]);
    // P2-C16 第 17 步：毒域跳伤与远程普攻要分开看，记下技能、效果与伤害类型。
    p.recordHit({ tick: 302, sourceId: 7n, targetId: 1n, hpDamage: 12, lethal: false, skillId: "e02_m205", effectId: "e02_field", damageType: "PERSISTENT" });
    expect(p.hitsTaken().at(-1)).toMatchObject({ tick: 302, skillId: "e02_m205", effectId: "e02_field", damageType: "PERSISTENT" });
  });

  it("本人收到的资源同步（第 11 步灵力不涨时交给后端）：tick、生命、灵力，只留最近 30 条，别人的不记", () => {
    const p = createDebugProbe(source());
    p.recordResource({ tick: 1, entityId: 7n, hp: 1, mp: 0, mpMax: 0 });
    for (let i = 0; i < 35; i++) p.recordResource({ tick: 10 + i, entityId: 1n, hp: 80, mp: 40 + i, mpMax: 90 });
    const syncs = p.resourceSyncs();
    expect(syncs).toHaveLength(30);
    expect(syncs[0]).toEqual({ tick: 15, hp: 80, mp: 45, mpMax: 90 });
  });

  it("本地预测位置（画面上的实时位置，米）：调试面板 250 毫秒才刷新一次，e2e 量停步要读这个", () => {
    expect(createDebugProbe(source({ predicted: () => ({ x: 7.25, y: 8.5 }) })).predicted()).toEqual({ x: 7.25, y: 8.5 });
    expect(createDebugProbe(source()).predicted()).toBeNull();
  });

  it("记下挂到自己身上的状态（服务端 tick、状态、来源技能、到期时刻），别人身上的不记", () => {
    const p = createDebugProbe(source());
    p.recordEffect({ tick: 50, targetId: 1n, statusId: "stun", sourceSkillId: "e01_m104", expiresAtUnixMs: 1600 });
    p.recordEffect({ tick: 51, targetId: 7n, statusId: "slow", sourceSkillId: "", expiresAtUnixMs: 0 });
    expect(p.effectsTaken()).toEqual([{ tick: 50, statusId: "stun", sourceSkillId: "e01_m104", expiresAtUnixMs: 1600 }]);
  });

  it("受伤时记下的自身位置优先取本地预测位置（服务端快照只在纠正时更新，2026-12-31 实跑停在传送点）", () => {
    const p = createDebugProbe(source({ predicted: () => ({ x: 6.5, y: 2 }) }));
    p.recordHit({ tick: 1, sourceId: 7n, targetId: 1n, hpDamage: 3, lethal: false });
    expect(p.hitsTaken()[0]).toMatchObject({ selfX: 6.5, selfY: 2 });
  });

  it("本人受到的伤害只留最近 20 条；来源已不在视野时种类与坐标为空", () => {
    const p = createDebugProbe(source());
    for (let i = 0; i < 25; i++) p.recordHit({ tick: i, sourceId: 404n, targetId: 1n, hpDamage: 1, lethal: i === 24 });
    const hits = p.hitsTaken();
    expect(hits).toHaveLength(20);
    expect(hits[0]?.tick).toBe(5);
    expect(hits.at(-1)).toMatchObject({ tick: 24, sourceId: "404", sourceKind: null, templateId: null, sourceX: null, sourceY: null, lethal: true });
  });
});
