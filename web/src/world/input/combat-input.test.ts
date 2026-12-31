import { describe, expect, it } from "vitest";
import { EntityKind } from "../../gen/shj/v1/common_types_pb";
import { LifeState } from "../../gen/shj/v1/world_combat_pb";
import type { PositionMm } from "../../state/world/types";
import { createCombatInput, type AttackIntent, type CombatInputState, type Targetable } from "./combat-input";

const MON = 10n;
const OTHER = 11n;
const RANGE = 2000;

const CHASE_MAX = 15000;

function setup(over: { clickToAttack?: boolean } = {}) {
  const entities = new Map<bigint, Targetable>();
  const notices: string[] = [];
  const put = (id: bigint, kind: EntityKind, x: number, life = LifeState.ALIVE): void => {
    entities.set(id, { id, kind, lifeState: life, position: { xMm: x, yMm: 0 } });
  };
  put(MON, EntityKind.MONSTER, 10000);
  put(OTHER, EntityKind.PLAYER, 3000);
  let self: PositionMm = { xMm: 0, yMm: 0 };
  const moves: PositionMm[] = [];
  const attacks: AttackIntent[] = [];
  let attackStops = 0;
  const states: CombatInputState[] = [];
  let stops = 0;
  const input = createCombatInput({
    config: { repathDistanceMm: 1000, clickToAttack: over.clickToAttack ?? false, autoChaseMaxMm: CHASE_MAX },
    entities: () => entities,
    selfPosition: () => self,
    basicAttackSkillId: () => "basic",
    attackRangeMm: () => RANGE,
    monsterKind: EntityKind.MONSTER,
    npcKind: EntityKind.NPC,
    aliveState: LifeState.ALIVE,
    moveTo: (p) => moves.push(p),
    stopMove: () => (stops += 1),
    attack: (a) => attacks.push(a),
    stopAttack: () => (attackStops += 1),
    onChange: (s) => states.push(s),
    notify: (n) => notices.push(n),
  });
  return {
    input, entities, moves, attacks, states, put, notices,
    attackStops: () => attackStops,
    stops: () => stops,
    setSelf: (p: PositionMm) => (self = p),
  };
}

describe("NPC 不能选为攻击目标（P2-C14）", () => {
  const NPC = 20n;

  it("点 NPC 不选中、不追击、不攻击，原来的目标保留", () => {
    const s = setup({ clickToAttack: true });
    s.put(NPC, EntityKind.NPC, 1000);
    s.input.clickEntity(OTHER);
    s.input.clickEntity(NPC);
    s.input.tick(0);
    expect(s.input.state()).toEqual({ selected: OTHER, chasing: false });
    expect(s.attacks).toHaveLength(0);
  });

  it("纯选中（目标切换、技能取目标）也选不中 NPC", () => {
    const s = setup();
    s.put(NPC, EntityKind.NPC, 1000);
    expect(s.input.select(NPC)).toBe(false);
    expect(s.input.state().selected).toBeNull();
  });
});

describe("选怪与追击", () => {
  it("点一次怪只选中，不追击也不攻击", () => {
    const s = setup();
    s.input.clickEntity(MON);
    s.input.tick(0);
    expect(s.input.state()).toEqual({ selected: MON, chasing: false });
    expect(s.moves).toHaveLength(0);
    expect(s.attacks).toHaveLength(0);
  });

  it("再点同一只怪进入追击，走到合法距离后提交普攻", () => {
    const s = setup();
    s.input.clickEntity(MON);
    s.input.clickEntity(MON);
    s.input.tick(0);
    expect(s.input.state().chasing).toBe(true);
    expect(s.moves).toEqual([{ xMm: 10000, yMm: 0 }]);
    expect(s.attacks).toHaveLength(0);
    s.setSelf({ xMm: 8500, yMm: 0 });
    s.input.tick(100);
    expect(s.stops()).toBe(1);
    expect(s.attacks).toEqual([{ skillId: "basic", targetEntityId: MON }]);
  });

  it("攻击键对已选中的怪进入追击", () => {
    const s = setup();
    s.input.clickEntity(MON);
    s.input.attackKey();
    expect(s.input.state().chasing).toBe(true);
  });

  it("没有选中时攻击键不动作", () => {
    const s = setup();
    s.input.attackKey();
    s.input.tick(0);
    expect(s.input.state()).toEqual({ selected: null, chasing: false });
    expect(s.moves).toHaveLength(0);
  });

  it("距离内只开启一次持续普攻（P1-S07：服务端按攻速出手），之后不重复提交", () => {
    const s = setup();
    s.setSelf({ xMm: 9000, yMm: 0 });
    s.input.clickEntity(MON);
    s.input.attackKey();
    s.input.tick(0);
    s.input.tick(200);
    s.input.tick(2000);
    expect(s.attacks).toHaveLength(1);
  });

  it("目标走出射程：客户端走近（服务端因移动停止持续普攻），回到射程后重新开启", () => {
    const s = setup();
    s.setSelf({ xMm: 9000, yMm: 0 });
    s.input.clickEntity(MON);
    s.input.attackKey();
    s.input.tick(0);
    s.put(MON, EntityKind.MONSTER, 15000);
    s.input.tick(100);
    expect(s.moves).toHaveLength(1);
    s.input.autoAttackStopped("moved");
    s.setSelf({ xMm: 14000, yMm: 0 });
    s.input.tick(200);
    expect(s.attacks).toHaveLength(2);
  });

  it("服务端因移动停止（MOVED）而目标仍在射程：下一帧重新开启", () => {
    const s = setup();
    s.setSelf({ xMm: 9000, yMm: 0 });
    s.input.clickEntity(MON);
    s.input.attackKey();
    s.input.tick(0);
    s.input.autoAttackStopped("moved");
    s.input.tick(100);
    expect(s.attacks).toHaveLength(2);
    expect(s.input.state().chasing).toBe(true);
  });

  it("玩家主动移动（点地、键盘）= 取消持续普攻：关闭、结束追击；随后到达的 MOVED 停止不会再自动开启，要再点一次怪", () => {
    const s = setup();
    s.setSelf({ xMm: 9000, yMm: 0 });
    s.input.clickEntity(MON);
    s.input.attackKey();
    s.input.tick(0);
    s.input.directMove();
    expect(s.attackStops()).toBe(1);
    s.input.autoAttackStopped("moved");
    s.input.tick(100);
    s.input.tick(2000);
    expect(s.input.state().chasing).toBe(false);
    expect(s.attacks).toHaveLength(1);
  });

  it("服务端以其他原因停止（目标死亡、无效、取消、切换、自己倒下）：结束追击，不再开启", () => {
    const s = setup();
    s.setSelf({ xMm: 9000, yMm: 0 });
    s.input.clickEntity(MON);
    s.input.attackKey();
    s.input.tick(0);
    s.input.autoAttackStopped("ended");
    s.input.tick(100);
    expect(s.input.state().chasing).toBe(false);
    expect(s.attacks).toHaveLength(1);
  });

  it("右键或 Esc 取消目标时关闭持续普攻", () => {
    const s = setup();
    s.setSelf({ xMm: 9000, yMm: 0 });
    s.input.clickEntity(MON);
    s.input.attackKey();
    s.input.tick(0);
    s.input.cancelTarget();
    expect(s.attackStops()).toBe(1);
  });

  // 系统菜单（总指挥 2026-12-02）：Esc 先取消目标；没有目标可取消时由调用方打开系统菜单。
  it("取消目标报告有没有真的取消：有目标为 true，没有为 false", () => {
    const s = setup();
    expect(s.input.cancelTarget()).toBe(false);
    s.input.clickEntity(MON);
    expect(s.input.cancelTarget()).toBe(true);
    expect(s.input.cancelTarget()).toBe(false);
  });

  it("目标移动超过阈值才重发追击路径", () => {
    const s = setup();
    s.input.clickEntity(MON);
    s.input.attackKey();
    s.input.tick(0);
    s.put(MON, EntityKind.MONSTER, 10500);
    s.input.tick(50);
    expect(s.moves).toHaveLength(1);
    s.put(MON, EntityKind.MONSTER, 12000);
    s.input.tick(100);
    expect(s.moves).toHaveLength(2);
  });

  it("目标死亡时取消追击与选中", () => {
    const s = setup();
    s.input.clickEntity(MON);
    s.input.attackKey();
    s.put(MON, EntityKind.MONSTER, 10000, LifeState.DEATH_COMMITTED);
    s.input.tick(0);
    expect(s.input.state()).toEqual({ selected: null, chasing: false });
    expect(s.stops()).toBe(1);
  });

  it("目标离开视野时取消追击与选中", () => {
    const s = setup();
    s.input.clickEntity(MON);
    s.input.attackKey();
    s.entities.delete(MON);
    s.input.tick(0);
    expect(s.input.state()).toEqual({ selected: null, chasing: false });
  });

  it("玩家直接移动取消追击，保留选中，且不去停掉玩家自己的移动", () => {
    const s = setup();
    s.input.clickEntity(MON);
    s.input.attackKey();
    s.input.tick(0);
    s.input.directMove();
    s.input.tick(50);
    expect(s.input.state()).toEqual({ selected: MON, chasing: false });
    expect(s.stops()).toBe(0);
    expect(s.attacks).toHaveLength(0);
  });

  // 总指挥 2026-12-31：选中精英普攻追击中按 Esc，追击与自动攻击一起停下、人原地站住；之后目标怎么动、服务端事件晚到，都不再发移动或攻击意图。
  it("追击中按 Esc：停步、关持续普攻，之后不再发移动或攻击", () => {
    const s = setup();
    s.input.clickEntity(MON);
    s.input.attackKey();
    s.input.tick(0);
    expect(s.moves).toHaveLength(1);
    s.setSelf({ xMm: 8500, yMm: 0 });
    s.input.tick(1);
    expect(s.attacks).toHaveLength(1);
    expect(s.input.cancelTarget()).toBe(true);
    expect(s.attackStops()).toBe(1);
    expect(s.input.state()).toEqual({ selected: null, chasing: false });
    s.put(MON, EntityKind.MONSTER, 14000);
    s.input.autoAttackStopped("moved");
    s.input.autoAttackStopped("ended");
    for (let t = 2; t < 10; t++) s.input.tick(t);
    s.input.directMoveEnd();
    s.input.tick(11);
    expect(s.moves).toHaveLength(1);
    expect(s.attacks).toHaveLength(1);
  });

  // 2026-12-31 实跑：Esc 停下后被精英再打一下，“被打时自动选中”又把它选上并接着普攻，人又追了过去。
  it("Esc 取消后被打不再自动选中；玩家自己再点怪、按攻击或 Tab 后恢复", () => {
    const s = setup();
    s.input.clickEntity(MON);
    s.input.attackKey();
    s.input.cancelTarget();
    expect(s.input.selectAttacker(MON)).toBe(false);
    expect(s.input.state().selected).toBeNull();
    s.input.select(OTHER);
    s.input.cancelTarget();
    expect(s.input.selectAttacker(MON)).toBe(false);
    s.input.clickEntity(MON);
    s.input.cancelTarget();
    s.input.attackKey();
    expect(s.input.selectAttacker(MON)).toBe(true);
    expect(s.input.state().selected).toBe(MON);
  });

  it("没按过 Esc（或 Esc 时本来没有目标）时被打照常自动选中", () => {
    const s = setup();
    expect(s.input.cancelTarget()).toBe(false);
    expect(s.input.selectAttacker(MON)).toBe(true);
  });

  it("走动追击途中按 Esc：发停步", () => {
    const s = setup();
    s.input.clickEntity(MON);
    s.input.attackKey();
    s.input.tick(0);
    const before = s.stops();
    s.input.cancelTarget();
    expect(s.stops()).toBe(before + 1);
  });

  it("右键只取消目标，并停止追击移动", () => {
    const s = setup();
    s.input.clickEntity(MON);
    s.input.attackKey();
    s.input.cancelTarget();
    expect(s.input.state()).toEqual({ selected: null, chasing: false });
    expect(s.stops()).toBe(1);
  });
});

describe("PC 点怪即攻击（clickToAttack，P1-C18）", () => {
  it("左键点一次怪：选中并立刻走近，进入距离后持续普攻", () => {
    const s = setup({ clickToAttack: true });
    s.input.clickEntity(MON);
    s.input.tick(0);
    expect(s.input.state()).toEqual({ selected: MON, chasing: true });
    expect(s.moves).toEqual([{ xMm: 10000, yMm: 0 }]);
    s.setSelf({ xMm: 9000, yMm: 0 });
    s.input.tick(100);
    s.input.tick(700);
    expect(s.attacks.map((a) => a.targetEntityId)).toEqual([MON]);
  });

  it("点到其他玩家仍只选中，不攻击", () => {
    const s = setup({ clickToAttack: true });
    s.input.clickEntity(OTHER);
    s.input.tick(0);
    expect(s.input.state()).toEqual({ selected: OTHER, chasing: false });
    expect(s.attacks).toHaveLength(0);
  });

  it("追击中点同一只怪不重置节奏（不重复提交）", () => {
    const s = setup({ clickToAttack: true });
    s.setSelf({ xMm: 9000, yMm: 0 });
    s.input.clickEntity(MON);
    s.input.tick(0);
    s.input.clickEntity(MON);
    s.input.tick(100);
    expect(s.attacks).toHaveLength(1);
  });
});

describe("其他玩家", () => {
  it("点到其他玩家只选中，再点、攻击键都不追击不攻击", () => {
    const s = setup();
    s.setSelf({ xMm: 2900, yMm: 0 });
    s.input.clickEntity(OTHER);
    s.input.clickEntity(OTHER);
    s.input.attackKey();
    s.input.tick(0);
    expect(s.input.state()).toEqual({ selected: OTHER, chasing: false });
    expect(s.attacks).toHaveLength(0);
    expect(s.moves).toHaveLength(0);
  });

  it("从怪切到另一个实体时结束追击", () => {
    const s = setup();
    s.input.clickEntity(MON);
    s.input.attackKey();
    s.input.clickEntity(OTHER);
    expect(s.input.state()).toEqual({ selected: OTHER, chasing: false });
  });
});

describe("纯选中 select(id)", () => {
  it("选中后只发选中变化，不追击不攻击不移动", () => {
    const s = setup();
    expect(s.input.select(MON)).toBe(true);
    s.input.tick(0);
    expect(s.input.state()).toEqual({ selected: MON, chasing: false });
    expect(s.states.at(-1)).toEqual({ selected: MON, chasing: false });
    expect(s.attacks).toHaveLength(0);
    expect(s.moves).toHaveLength(0);
  });

  it("对已选中的怪再调用 select 不会进入追击（区别于 clickEntity）", () => {
    const s = setup();
    s.input.select(MON);
    s.input.select(MON);
    expect(s.input.state().chasing).toBe(false);
  });

  it("切到别的目标时取消正在进行的追击", () => {
    const s = setup();
    s.input.clickEntity(MON);
    s.input.clickEntity(MON);
    expect(s.input.state().chasing).toBe(true);
    expect(s.input.select(OTHER)).toBe(true);
    expect(s.input.state()).toEqual({ selected: OTHER, chasing: false });
    expect(s.stops()).toBeGreaterThan(0);
  });

  it("不存在或已死亡的实体不能选中，原选中不变", () => {
    const s = setup();
    s.input.select(MON);
    s.put(12n, EntityKind.MONSTER, 500, LifeState.DEATH_COMMITTED);
    expect(s.input.select(99n)).toBe(false);
    expect(s.input.select(12n)).toBe(false);
    expect(s.input.state().selected).toBe(MON);
  });
});

// 总指挥 2026-12-26 手感裁定①：按技能时目标在射程外，先沿寻路走近，进入该技能射程再发施法意图（判定照旧在服务端）。
describe("走近再放", () => {
  it("选中的怪在射程内：立即放，不走", () => {
    const s = setup();
    s.input.select(MON);
    s.setSelf({ xMm: 8000, yMm: 0 });
    let casts = 0;
    expect(s.input.approachThen(3000, () => (casts += 1))).toBe("now");
    expect(casts).toBe(1);
    expect(s.moves).toHaveLength(0);
  });

  it("射程外：先走向怪，走进该技能射程那一帧停步并放一次；之后不重复放", () => {
    const s = setup();
    s.input.select(MON);
    let casts = 0;
    expect(s.input.approachThen(3000, () => (casts += 1))).toBe("approach");
    s.input.tick(0);
    expect(s.moves).toEqual([{ xMm: 10000, yMm: 0 }]);
    expect(casts).toBe(0);
    s.setSelf({ xMm: 7500, yMm: 0 });
    s.input.tick(16);
    expect(casts).toBe(1);
    expect(s.stops()).toBeGreaterThan(0);
    s.input.tick(32);
    expect(casts).toBe(1);
    expect(s.input.state().chasing).toBe(false);
    expect(s.attacks).toHaveLength(0);
  });

  it("原来在追击普攻：走近放完技能后接着普攻", () => {
    const s = setup();
    s.input.select(MON);
    s.input.attackKey();
    let casts = 0;
    s.input.approachThen(3000, () => (casts += 1));
    s.setSelf({ xMm: 7500, yMm: 0 });
    s.input.tick(0);
    expect(casts).toBe(1);
    expect(s.input.state().chasing).toBe(true);
    s.setSelf({ xMm: 8500, yMm: 0 });
    s.input.tick(16);
    expect(s.attacks).toEqual([{ skillId: "basic", targetEntityId: MON }]);
  });

  it("没有选中敌对目标：不处理（调用方照常放）；走近途中手动移动取消这次施放", () => {
    const s = setup();
    expect(s.input.approachThen(3000, () => undefined)).toBe("none");
    s.input.select(OTHER);
    expect(s.input.approachThen(3000, () => undefined)).toBe("none");
    s.input.select(MON);
    let casts = 0;
    s.input.approachThen(3000, () => (casts += 1));
    s.input.tick(0);
    s.input.directMove();
    s.setSelf({ xMm: 7500, yMm: 0 });
    s.input.tick(16);
    expect(casts).toBe(0);
  });
});

// 方向键躲技能（总指挥 2026-12-26）：按方向键立即中断追击；松开后，目标还在、还是怪、期间没有手动换目标或取消，就恢复自动攻击。
describe("松开方向键后恢复自动攻击", () => {
  const engagedSetup = () => {
    const s = setup();
    s.setSelf({ xMm: 9000, yMm: 0 });
    s.input.clickEntity(MON);
    s.input.attackKey();
    s.input.tick(0);
    expect(s.attacks).toHaveLength(1);
    s.input.directMove();
    s.input.autoAttackStopped("moved");
    expect(s.input.state().chasing).toBe(false);
    return s;
  };

  it("松开后恢复追击，回到射程重新开普攻", () => {
    const s = engagedSetup();
    s.input.directMoveEnd();
    expect(s.input.state().chasing).toBe(true);
    s.input.tick(100);
    expect(s.attacks).toHaveLength(2);
  });

  it("按方向键前没有在追击：松开后不开打", () => {
    const s = setup();
    s.input.clickEntity(MON);
    s.input.directMove();
    s.input.directMoveEnd();
    expect(s.input.state().chasing).toBe(false);
  });

  it("期间目标死了：不恢复", () => {
    const s = engagedSetup();
    s.put(MON, EntityKind.MONSTER, 10000, LifeState.DYING_LOCKED);
    s.input.tick(50);
    s.input.directMoveEnd();
    expect(s.input.state().chasing).toBe(false);
    expect(s.attacks).toHaveLength(1);
  });

  it("期间取消目标或换了目标：不恢复", () => {
    const a = engagedSetup();
    a.input.cancelTarget();
    a.input.directMoveEnd();
    expect(a.input.state().chasing).toBe(false);
    const b = engagedSetup();
    b.input.select(OTHER);
    b.input.directMoveEnd();
    expect(b.input.state().chasing).toBe(false);
  });

  it("只恢复一次：再松一次不重复开启", () => {
    const s = engagedSetup();
    s.input.directMoveEnd();
    s.input.directMove();
    s.input.cancelTarget();
    s.input.directMoveEnd();
    expect(s.input.state().chasing).toBe(false);
  });
});

describe("怪物回位时停止自动攻击与追击（ISS-359，总指挥 2026-12-27）", () => {
  const returning = (s: ReturnType<typeof setup>, on: boolean, x = 3000): void => {
    s.entities.set(MON, { id: MON, kind: EntityKind.MONSTER, lifeState: LifeState.ALIVE, position: { xMm: x, yMm: 0 }, returning: on });
  };

  it("追击普攻中目标开始回位：发停止普攻、停步、结束追击，目标保留选中", () => {
    const s = setup({ clickToAttack: true });
    returning(s, false, 1000);
    s.input.clickEntity(MON);
    s.input.tick(0);
    expect(s.attacks).toHaveLength(1);
    returning(s, true, 1000);
    s.input.tick(16);
    expect(s.attackStops()).toBe(1);
    expect(s.stops()).toBeGreaterThan(0);
    expect(s.input.state()).toEqual({ selected: MON, chasing: false });
  });

  it("回位结束后不自动恢复：目标再走开、回来都不追，要再按攻击键", () => {
    const s = setup({ clickToAttack: true });
    returning(s, false, 1000);
    s.input.clickEntity(MON);
    s.input.tick(0);
    returning(s, true, 6000);
    s.input.tick(16);
    returning(s, false, 6000);
    s.input.tick(32);
    expect(s.input.state().chasing).toBe(false);
    expect(s.moves).toHaveLength(0);
    s.input.attackKey();
    s.input.tick(48);
    expect(s.input.state().chasing).toBe(true);
    expect(s.moves).toHaveLength(1);
  });

  it("目标回位中：按攻击键、点它、走近再放都不追击", () => {
    const s = setup({ clickToAttack: true });
    returning(s, true, 6000);
    s.input.clickEntity(MON);
    s.input.attackKey();
    s.input.tick(0);
    expect(s.input.state()).toEqual({ selected: MON, chasing: false });
    expect(s.input.approachThen(RANGE, () => undefined)).toBe("none");
    expect(s.moves).toHaveLength(0);
  });

  it("方向键松开时目标正在回位：不恢复追击", () => {
    const s = setup({ clickToAttack: true });
    returning(s, false, 6000);
    s.input.clickEntity(MON);
    s.input.tick(0);
    s.input.directMove();
    returning(s, true, 6000);
    s.input.directMoveEnd();
    s.input.tick(16);
    expect(s.input.state().chasing).toBe(false);
  });
});

describe("自动追击距离上限（ISS-359）", () => {
  const far = (s: ReturnType<typeof setup>, x: number): void => s.put(MON, EntityKind.MONSTER, x);

  it("一段追击自己走超过上限就停下、提示目标太远，目标保留选中", () => {
    const s = setup({ clickToAttack: true });
    far(s, 40000);
    s.input.clickEntity(MON);
    for (let x = 0; x <= 15000; x += 1000) {
      s.setSelf({ xMm: x, yMm: 0 });
      s.input.tick(x);
    }
    expect(s.input.state().chasing).toBe(true);
    s.setSelf({ xMm: 16000, yMm: 0 });
    s.input.tick(16000);
    expect(s.input.state()).toEqual({ selected: MON, chasing: false });
    expect(s.notices).toEqual(["target-too-far"]);
    expect(s.stops()).toBeGreaterThan(0);
  });

  it("走进射程开打后重新计数：两段各 10 米的追击不触发上限", () => {
    const s = setup({ clickToAttack: true });
    far(s, 12000);
    s.input.clickEntity(MON);
    for (let x = 0; x <= 10000; x += 1000) {
      s.setSelf({ xMm: x, yMm: 0 });
      s.input.tick(x);
    }
    expect(s.attacks).toHaveLength(1);
    far(s, 22000);
    for (let x = 10000; x <= 20000; x += 1000) {
      s.setSelf({ xMm: x, yMm: 0 });
      s.input.tick(20000 + x);
    }
    expect(s.input.state().chasing).toBe(true);
    expect(s.notices).toHaveLength(0);
    expect(s.attacks).toHaveLength(2);
  });

  it("走近再放同样受上限约束，超出就不放", () => {
    const s = setup();
    far(s, 40000);
    s.input.select(MON);
    let cast = 0;
    expect(s.input.approachThen(RANGE, () => (cast += 1))).toBe("approach");
    for (let x = 0; x <= 16000; x += 1000) {
      s.setSelf({ xMm: x, yMm: 0 });
      s.input.tick(x);
    }
    expect(cast).toBe(0);
    expect(s.input.state().chasing).toBe(false);
    expect(s.notices).toEqual(["target-too-far"]);
  });

  it("手动移动不计入：直接移动打断后再按攻击键，从零计", () => {
    const s = setup({ clickToAttack: true });
    far(s, 40000);
    s.input.clickEntity(MON);
    for (let x = 0; x <= 10000; x += 1000) {
      s.setSelf({ xMm: x, yMm: 0 });
      s.input.tick(x);
    }
    s.input.directMove();
    s.setSelf({ xMm: 14000, yMm: 0 });
    s.input.attackKey();
    for (let x = 14000; x <= 26000; x += 1000) {
      s.setSelf({ xMm: x, yMm: 0 });
      s.input.tick(x);
    }
    expect(s.input.state().chasing).toBe(true);
    expect(s.notices).toHaveLength(0);
  });
});
