import { create, type MessageInitShape } from "@bufbuild/protobuf";
import { describe, expect, it } from "vitest";
import { EntityKind, EntityRefSchema } from "../gen/shj/v1/common_types_pb";
import { AttributesSyncSchema, LifeState, SkillDisplaySchema } from "../gen/shj/v1/world_combat_pb";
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
  let t = 0;
  const c = createWorldController({
    store,
    bake,
    nav,
    sendIntent: (p) => (sent.push(p), `req-${sent.length}`),
    correctionThresholdMm: () => 1000,
    pathMaxPoints: () => pathMaxPoints,
    now: () => t,
    notify: (n) => notices.push(n),
    onCombatChange: () => undefined,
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
      events: [create(WorldEventSchema, { event: { case: "attributesSync", value: create(AttributesSyncSchema, { panelVersion: 2n, stats: [{ statId: "MOVE_SPEED", value: 4000n }] }) } })],
    }),
    10,
  );
  const step = (ms: number): void => {
    t += ms;
    c.frame(ms, t);
  };
  return { store, c, sent, notices, step };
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

  it("点地寻路：规划路径、复核后发路径意图；不可达时提示", () => {
    const { c, sent, notices, step } = setup();
    c.moveInput.pointerDown("left", { x: 5, y: 8 });
    step(50);
    expect(cases(sent)).toContain("moveIntent");
    c.moveInput.pointerUp("left");
    c.moveInput.pointerDown("left", { x: 10, y: 7 }); // 墙内
    expect(notices).toEqual(["unreachable"]);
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

  it("点超距怪物：第一次只选中，第二次追击，走到合法距离后提交普攻", () => {
    const { c, sent, step } = setup([appearance(7n, 12000, 12500)]);
    c.combat.clickEntity(7n);
    expect(c.combat.state()).toEqual({ selected: 7n, chasing: false });
    expect(cases(sent)).not.toContain("skillSubmit");
    c.combat.clickEntity(7n);
    expect(c.combat.state().chasing).toBe(true);
    for (let i = 0; i < 400 && !cases(sent).includes("skillSubmit"); i += 1) step(50);
    const submit = sent.find((p) => p.case === "skillSubmit");
    expect(submit?.case === "skillSubmit" ? submit.value.targetEntityId : 0n).toBe(7n);
  });

  it("普攻合法距离取服务端下发的 range_mm：7 米外的怪在 8 米射程内，不追击直接提交", () => {
    const { c, sent, step } = setup([appearance(7n, 12000, 6000)], [{ skillId: "qmj_a1", rangeMm: 8000 }]);
    c.combat.clickEntity(7n);
    c.combat.attackKey();
    step(10);
    const submit = sent.find((p) => p.case === "skillSubmit");
    expect(submit?.case === "skillSubmit" ? submit.value.targetEntityId : 0n).toBe(7n);
    expect(cases(sent)).not.toContain("moveIntent");
  });

  it("近处的怪：攻击键直接提交普攻，castSeq 递增", () => {
    const { c, sent, step } = setup([appearance(7n, 5500, 6000)]);
    c.combat.clickEntity(7n);
    c.combat.attackKey();
    step(10);
    step(400);
    const seqs = sent.flatMap((p) => (p.case === "skillSubmit" ? [p.value.castSeq] : []));
    expect(seqs.length).toBeGreaterThanOrEqual(2);
    expect(seqs[1]).toBe((seqs[0] ?? 0) + 1);
  });

  it("技能键与普攻共用同一个 castSeq 序号源，技能意图带技能 ID 与目标", () => {
    const { c, sent, step } = setup([appearance(7n, 5500, 6000)]);
    c.combat.clickEntity(7n);
    c.combat.attackKey();
    step(10);
    c.skills.cast("qmj_s2", { dir: null, fraction: 0 });
    const submits = sent.flatMap((p) => (p.case === "skillSubmit" ? [p.value] : []));
    expect(submits.map((s) => s.skillId)).toEqual(["qmj_a1", "qmj_s2"]);
    expect(submits[1]?.castSeq).toBe((submits[0]?.castSeq ?? 0) + 1);
    expect(submits[1]?.targetEntityId).toBe(7n);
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
