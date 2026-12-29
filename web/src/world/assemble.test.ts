import { create, type MessageInitShape } from "@bufbuild/protobuf";
import { describe, expect, it, vi } from "vitest";
import { EntityKind, EntityRefSchema } from "../gen/shj/v1/common_types_pb";
import { AttributesSyncSchema, AutoAttackStoppedSchema, AutoAttackStopReason, LifeState, SkillDisplaySchema } from "../gen/shj/v1/world_combat_pb";
import type { DownlinkMessage } from "../net";
import { EntityAppearanceSchema, EntityLeftSchema, LeaveReason, SelfStateSchema, WorldEventSchema } from "../gen/shj/v1/world_pb";
import type { KnownPayload } from "../net/codec";
import { createWorldStore } from "../state/world";
import { appearance, snapshotEnvelope, TEST_PARAMS, updateEnvelope } from "../state/world/testing/fixtures";
import { createWorldController, type ControllerNotice } from "./assemble";
import { buildNavGrid } from "./movement/navgrid";
import { parseBakedMap } from "./predict/bake-map";
import { whiteboxFromBake } from "./predict/nav-source";
import { readSampleJson } from "./predict/testing";
import { TEST_SKILLS } from "./testing/skill-displays";

const bake = parseBakedMap(readSampleJson("expected.bake.json"));
const nav = buildNavGrid(whiteboxFromBake(bake, { xMm: 5000, yMm: 6000 }), 0.5);

function setup(monsters = [appearance(7n, 6500, 6000)], skills: readonly MessageInitShape<typeof SkillDisplaySchema>[] = TEST_SKILLS, pathMaxPoints = 0) {
  const store = createWorldStore(TEST_PARAMS);
  const sent: KnownPayload[] = [];
  const notices: ControllerNotice[] = [];
  const walkEnds: string[] = [];
  const walkCauses: string[] = [];
  const playerMoves: string[] = [];
  const unreachable: { x: number; y: number }[] = [];
  const listeners: ((m: DownlinkMessage) => void)[] = [];
  let t = 0;
  const c = createWorldController({
    subscribeDownlink: (l) => (listeners.push(l), () => undefined),
    store,
    bake,
    nav,
    sendIntent: (p) => (sent.push(p), `req-${sent.length}`),
    correctionThresholdMm: () => 1000,
    pathMaxPoints: () => pathMaxPoints,
    now: () => t,
    notify: (n) => notices.push(n),
    onCombatChange: () => undefined,
    onWalkEnd: (r, _n, cause) => {
      walkEnds.push(r);
      walkCauses.push(cause ?? "");
    },
    onPlayerMove: () => playerMoves.push("move"),
    onUnreachable: (x, y) => unreachable.push({ x, y }),
  });
  const self = create(SelfStateSchema, {
    entityId: 1n,
    characterId: "c-1",
    name: "me",
    position: { xMm: 5000, yMm: 6000 },
    facing: { angleMdeg: 0 },
    lifeState: LifeState.ALIVE,
    hp: 80n,
    hpMax: 100n,
    basicAttackSkillId: "qmj_a1",
    skills: skills.map((d) => create(SkillDisplaySchema, d)),
  });
  store.applyEnvelope(snapshotEnvelope(100, monsters, { self }), 0);
  store.applyEnvelope(
    updateEnvelope(101, {
      events: [create(WorldEventSchema, { event: { case: "attributesSync", value: create(AttributesSyncSchema, { panelVersion: 2n, stats: [{ statId: "MOVE_SPEED", value: 4000n }], effectiveMoveSpeedMmS: 4000n }) } })],
    }),
    10,
  );
  const step = (ms: number): void => {
    t += ms;
    c.frame(ms, t);
  };
  /** 模拟服务端下发一条“持续普攻停止”。 */
  const autoAttackStopped = (reason: AutoAttackStopReason): void => {
    const ev = create(WorldEventSchema, { event: { case: "autoAttackStopped", value: create(AutoAttackStoppedSchema, { targetEntityId: 7n, reason }) } });
    const envelope = updateEnvelope(102, { events: [ev] });
    for (const l of listeners) l({ kind: "push", requestId: "", envelope: envelope as unknown as DownlinkMessage["envelope"] });
  };
  /** 只走时钟不跑帧（切后台时没有帧，定时器照走）。 */
  const advanceClock = (ms: number): void => {
    t += ms;
    vi.advanceTimersByTime(ms);
  };
  return { store, c, sent, notices, walkEnds, walkCauses, playerMoves, unreachable, step, autoAttackStopped, advanceClock };
}

const cases = (sent: readonly KnownPayload[]): string[] => sent.map((p) => p.case ?? "");

describe("世界装配：状态层、预测器与输入", () => {
  it("快照后自身预测位置取自权威位置（米）", () => {
    const { c } = setup();
    const v = c.selfView(0);
    expect(v).not.toBeNull();
    expect(v?.x).toBeCloseTo(5, 6);
    expect(v?.y).toBeCloseTo(6, 6);
  });

  it("方向移动：本地预测推进，并向服务端发移动意图", () => {
    const { c, sent, step } = setup();
    c.moveInput.keyDown("KeyD");
    step(100);
    step(100);
    expect(cases(sent)).toContain("moveIntent");
    expect(c.selfView(200)?.x).toBeGreaterThan(5);
  });

  it("失焦全部释放：不等下一帧马上发停步（切后台后没有帧）；闸门未到时由定时器补发", () => {
    vi.useFakeTimers();
    try {
      const { c, sent, step, advanceClock } = setup();
      c.moveInput.keyDown("KeyD");
      step(100);
      step(150);
      const n = sent.length;
      c.moveInput.releaseAll();
      expect(sent.length, "失焦当下就发出停步，不等帧").toBe(n + 1);
      // 起步刚发出就失焦：闸门未到，定时器到点补发。
      c.moveInput.keyDown("KeyW");
      step(80);
      const m = sent.length;
      c.moveInput.releaseAll();
      expect(sent.length).toBe(m);
      for (let i = 0; i < 10; i++) advanceClock(10);
      expect(sent.length).toBe(m + 1);
      expect(sent.at(-1)?.case).toBe("moveStop");
    } finally {
      vi.useRealTimers();
    }
  });

  it("点地寻路：规划路径、复核后发路径意图；不可达时提示", () => {
    const { c, sent, notices, step } = setup();
    c.moveInput.pointerDown("left", { x: 5, y: 8 });
    step(50);
    expect(cases(sent)).toContain("moveIntent");
    c.moveInput.pointerUp("left");
    c.moveInput.pointerDown("left", { x: 10, y: 7 }); // 墙内
    expect(notices).toEqual(["unreachable"]);
  });

  // 手感裁定⑦：点到走不过去的地方，在落点画一个红叉（落点由控制器报给世界层）。
  it("点地不可达：把点下的世界坐标报给 onUnreachable", () => {
    const { c, unreachable } = setup();
    c.moveInput.pointerDown("left", { x: 10, y: 7 });
    expect(unreachable).toEqual([{ x: 10, y: 7 }]);
  });

  it("点地寻路提交前简化：路点数不多于寻路原始结果，终点不变", () => {
    const { c, sent, step } = setup();
    const raw = nav.findPath({ x: 5, y: 6 }, { x: 15, y: 7 });
    c.moveInput.pointerDown("left", { x: 15, y: 7 });
    step(50);
    const first = sent.find((p) => p.case === "moveIntent");
    const mode = first?.case === "moveIntent" ? first.value.mode : undefined;
    const pts = mode?.case === "path" ? mode.value.waypoints : [];
    expect(pts.length).toBeGreaterThan(0);
    expect(pts.length).toBeLessThanOrEqual(raw?.length ?? 0);
    expect(pts[pts.length - 1]).toMatchObject({ xMm: 15000, yMm: 7000 });
  });

  it("握手下发 path_max_points 时分段提交：每条路径意图不超限，走到终点", () => {
    const { c, sent, step } = setup([], TEST_SKILLS, 1);
    c.moveInput.pointerDown("left", { x: 15, y: 7 });
    c.moveInput.pointerUp("left");
    for (let i = 0; i < 600; i += 1) step(50);
    const lens = sent.flatMap((p) => (p.case === "moveIntent" && p.value.mode.case === "path" ? [p.value.mode.value.waypoints.length] : []));
    expect(lens.length).toBeGreaterThan(0);
    expect(Math.max(...lens)).toBeLessThanOrEqual(1);
    const v = c.selfView(0);
    expect(Math.hypot((v?.x ?? 0) - 15, (v?.y ?? 0) - 7)).toBeLessThan(0.3);
  });

  it("PC 点超距怪物一次：选中并追击，走到合法距离后提交普攻（P1-C18 clickToAttack）", () => {
    const { c, sent, step } = setup([appearance(7n, 12000, 12500)]);
    c.combat.clickEntity(7n);
    expect(c.combat.state()).toEqual({ selected: 7n, chasing: true });
    for (let i = 0; i < 400 && !cases(sent).includes("autoAttack"); i += 1) step(50);
    const on = sent.find((p) => p.case === "autoAttack");
    expect(on?.case === "autoAttack" ? [on.value.targetEntityId, on.value.on] : null).toEqual([7n, true]);
  });

  it("普攻合法距离取服务端下发的 range_mm：7 米外的怪在 8 米射程内，不追击直接提交", () => {
    const { c, sent, step } = setup([appearance(7n, 12000, 6000)], [{ skillId: "qmj_a1", rangeMm: 8000 }]);
    c.combat.clickEntity(7n);
    c.combat.attackKey();
    step(10);
    const on = sent.find((p) => p.case === "autoAttack");
    expect(on?.case === "autoAttack" ? on.value.targetEntityId : 0n).toBe(7n);
    expect(cases(sent)).not.toContain("moveIntent");
  });

  it("近处的怪：攻击键开启一次持续普攻（P1-S07），之后不再逐次提交普攻", () => {
    const { c, sent, step } = setup([appearance(7n, 5500, 6000)]);
    c.combat.clickEntity(7n);
    c.combat.attackKey();
    step(10);
    step(400);
    step(2000);
    expect(sent.filter((p) => p.case === "autoAttack")).toHaveLength(1);
    expect(cases(sent)).not.toContain("skillSubmit");
  });

  it("服务端以 MOVED 停止持续普攻：追击照常、仍在射程就重新开启；以目标死亡停止：结束追击", () => {
    const { c, sent, step, autoAttackStopped } = setup([appearance(7n, 5500, 6000)]);
    c.combat.clickEntity(7n);
    step(10);
    autoAttackStopped(AutoAttackStopReason.MOVED);
    step(10);
    expect(sent.filter((p) => p.case === "autoAttack" && p.value.on)).toHaveLength(2);
    autoAttackStopped(AutoAttackStopReason.TARGET_DEAD);
    step(10);
    expect(c.combat.state().chasing).toBe(false);
    expect(sent.filter((p) => p.case === "autoAttack" && p.value.on)).toHaveLength(2);
  });

  it("持续普攻中放技能：技能意图带技能 ID 与目标，持续普攻不关闭（服务端前摇结束自动接回）", () => {
    const { c, sent, step } = setup([appearance(7n, 5500, 6000)]);
    c.combat.clickEntity(7n);
    c.combat.attackKey();
    step(10);
    c.skills.cast("qmj_s2", { dir: null, fraction: 0 });
    const submits = sent.flatMap((p) => (p.case === "skillSubmit" ? [p.value] : []));
    expect(submits.map((s) => s.skillId)).toEqual(["qmj_s2"]);
    expect(submits[0]?.targetEntityId).toBe(7n);
    expect(sent.filter((p) => p.case === "autoAttack" && !p.value.on)).toHaveLength(0);
    expect(c.skills.ui().pendingSkillId).toBe("qmj_s2");
  });

  it("技能意图的朝向用自己的预测位置算：方向技能没有拖拽且有目标时朝向目标", () => {
    const { c, sent } = setup([appearance(7n, 5000, 9000)]);
    c.combat.clickEntity(7n);
    c.skills.cast("qmj_a1", { dir: null, fraction: 0 });
    const s = sent.find((p) => p.case === "skillSubmit");
    expect(s?.case === "skillSubmit" ? s.value.facing?.angleMdeg : -1).toBe(90000);
  });

  it("点到其他玩家只选中，不产生攻击意图", () => {
    const base = appearance(9n, 5500, 6000);
    const player = create(EntityAppearanceSchema, { ...base, ref: create(EntityRefSchema, { entityId: 9n, kind: EntityKind.PLAYER }) });
    const { c, sent, step } = setup([player]);
    c.combat.clickEntity(9n);
    c.combat.attackKey();
    step(500);
    expect(cases(sent)).not.toContain("skillSubmit");
    expect(cases(sent)).not.toContain("autoAttack");
  });

  it("目标离开视野：取消选中与追击", () => {
    const { c, store, step } = setup();
    c.combat.clickEntity(7n);
    c.combat.clickEntity(7n);
    store.applyEnvelope(updateEnvelope(102, { left: [create(EntityLeftSchema, { entityId: 7n, reason: LeaveReason.OUT_OF_RANGE })] }), 20);
    step(50);
    expect(c.combat.state()).toEqual({ selected: null, chasing: false });
  });
});

describe("走向 NPC（P2-C14）：与点地移动同一条路，走路结束通知一次", () => {
  it("walkTo 规划路径并发路径意图；到达时通知 arrived", () => {
    const { c, sent, walkEnds, step } = setup([]);
    expect(c.walkTo({ xMm: 7000, yMm: 6000 })).toBe(true);
    step(16);
    expect(cases(sent)).toContain("moveIntent");
    for (let i = 0; i < 200 && walkEnds.length === 0; i++) step(16);
    expect(walkEnds).toEqual(["arrived"]);
  });

  // 任务导航埋点（navigation.route.result 的 deviation_s，总指挥 2026-12-26）：走向目标途中玩家手动移动算打断，通知 interrupted 一次。
  it("walkTo 途中按方向键或点别处：通知 interrupted；普通点地移动中再点地不通知", () => {
    const keyed = setup([]);
    keyed.c.walkTo({ xMm: 7000, yMm: 6000 });
    keyed.step(16);
    keyed.c.moveInput.keyDown("KeyD");
    keyed.step(16);
    expect(keyed.walkEnds).toEqual(["interrupted"]);
    keyed.c.moveInput.releaseAll();
    const clicked = setup([]);
    clicked.c.walkTo({ xMm: 7000, yMm: 6000 });
    clicked.step(16);
    clicked.c.moveInput.pointerDown("left", { x: 5, y: 8 });
    expect(clicked.walkEnds).toEqual(["interrupted"]);
    clicked.c.moveInput.pointerUp("left");
    clicked.c.moveInput.pointerDown("left", { x: 6, y: 7 });
    expect(clicked.walkEnds).toEqual(["interrupted"]);
  });

  // 2026-12-29 试玩脚本实跑：任务寻路途中被怪打，自动选中并追击，打死后停步，寻路既没走完也没报结束，追踪栏一直“寻路中”。
  it("walkTo 途中被追击接管移动（被打自动选中、攻击键）：通知 interrupted 一次，原因 combat；不算玩家移动", () => {
    const { c, walkEnds, walkCauses, playerMoves, step } = setup([appearance(7n, 12000, 12500)]);
    c.walkTo({ xMm: 7000, yMm: 6000 });
    step(16);
    c.combat.select(7n);
    c.combat.attackKey();
    for (let i = 0; i < 20; i += 1) step(50);
    expect(walkEnds).toEqual(["interrupted"]);
    expect(walkCauses).toEqual(["combat"]);
    expect(playerMoves).toEqual([]);
  });

  it("玩家按方向键、点地面：通知 onPlayerMove（打完续走据此取消）；打断原因 input", () => {
    const keyed = setup([]);
    keyed.c.walkTo({ xMm: 7000, yMm: 6000 });
    keyed.step(16);
    keyed.c.moveInput.keyDown("KeyD");
    keyed.step(16);
    expect(keyed.playerMoves.length).toBeGreaterThan(0);
    expect(keyed.walkCauses).toEqual(["input"]);
    keyed.c.moveInput.releaseAll();
    const clicked = setup([]);
    clicked.c.moveInput.pointerDown("left", { x: 5, y: 8 });
    expect(clicked.playerMoves.length).toBeGreaterThan(0);
  });

  it("walkTo 途中选中近处的怪直接普攻（不追击、不停步）：寻路照走，到达时通知 arrived", () => {
    const { c, walkEnds, step } = setup([appearance(7n, 6000, 6000)]);
    c.walkTo({ xMm: 7000, yMm: 6000 });
    step(16);
    c.combat.select(7n);
    for (let i = 0; i < 200 && walkEnds.length === 0; i++) step(16);
    expect(walkEnds).toEqual(["arrived"]);
  });

  it("走不过去：walkTo 返回 false，不发移动意图", () => {
    const { c, sent, walkEnds } = setup([]);
    expect(c.walkTo({ xMm: 10000, yMm: 7000 })).toBe(false);
    expect(cases(sent)).not.toContain("moveIntent");
    expect(walkEnds).toEqual([]);
  });
});

describe("换图时停掉旧会话（town01 2026-12-17 过门坐标 bug）", () => {
  it("halt 之后：在途点地路径不再重发，按键、点地、走向 NPC、技能都不再发任何意图", () => {
    const { c, sent, step } = setup();
    c.moveInput.pointerDown("left", { x: 5, y: 8 });
    step(50);
    expect(cases(sent)).toContain("moveIntent");
    c.halt();
    const before = sent.length;
    for (let i = 0; i < 20; i += 1) step(100);
    c.moveInput.keyDown("KeyD");
    step(100);
    c.moveInput.keyUp("KeyD");
    c.moveInput.pointerUp("left");
    c.moveInput.pointerDown("left", { x: 6, y: 9 });
    step(100);
    c.walkTo({ xMm: 6000, yMm: 9000 });
    c.combat.clickEntity(7n);
    c.combat.clickEntity(7n);
    c.combat.attackKey();
    step(300);
    expect(sent.slice(before)).toEqual([]);
  });

  it("halt 时丢弃在途路径：预测不再前进（旧图坐标不再被画出来或报出去）", () => {
    const { c, step } = setup();
    c.moveInput.pointerDown("left", { x: 5, y: 8 });
    step(100);
    c.halt();
    const at = c.selfView(0);
    for (let i = 0; i < 10; i += 1) step(100);
    expect(c.selfView(0)).toEqual(at);
  });
});
