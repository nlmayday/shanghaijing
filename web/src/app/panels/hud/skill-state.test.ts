import { describe, expect, it } from "vitest";
import { th } from "../../../i18n/hud";
import { isCastable, skillKeyState, type SkillStateContext } from "./skill-state";
import { NO_SKILL_TIP, type HudSkill } from "./skill-types";

const SKILL: HudSkill = {
  skillId: "qmj_a1",
  slot: "s1",
  tip: NO_SKILL_TIP,
  name: "破军斩",
  aimKind: "direction",
  shape: { kind: "sector", radiusM: 2.5, angleDeg: 90 },
  rangeM: 2.5,
  unlocked: true,
  cooldownLeftMs: 0,
  cooldownTotalMs: 5000,
  resourceShort: false,
  noTarget: false,
  outOfRange: false,
  baseCooldownMs: 5000,
  offensive: true,
};
const CTX: SkillStateContext = { net: "ok", casting: false, pendingSkillId: null, alive: true, inSafeZone: false };

describe("技能键状态（UI-HUD-003）", () => {
  it("可用：没有任何限制时 ready，没有原因", () => {
    expect(skillKeyState(SKILL, CTX)).toEqual({ kind: "ready" });
  });

  it("弱网照常可用", () => {
    expect(skillKeyState(SKILL, { ...CTX, net: "weak" }).kind).toBe("ready");
  });

  const disabled: readonly [string, HudSkill, Partial<SkillStateContext>, string][] = [
    ["未解锁", { ...SKILL, unlocked: false }, {}, "locked"],
    ["冷却中", { ...SKILL, cooldownLeftMs: 2300 }, {}, "cooldown"],
    ["资源不足", { ...SKILL, resourceShort: true }, {}, "no-resource"],
    ["超距", { ...SKILL, outOfRange: true }, {}, "out-of-range"],
    ["缺目标", { ...SKILL, aimKind: "target", noTarget: true }, {}, "no-target"],
    ["动作锁定", SKILL, { casting: true }, "action-locked"],
    ["重连中", SKILL, { net: "reconnecting" }, "net-locked"],
    ["已断开", SKILL, { net: "down" }, "net-locked"],
    ["已倒下", SKILL, { alive: false }, "dead"],
    ["安全区内的攻击技能", SKILL, { inSafeZone: true }, "safe-zone"],
  ];

  it.each(disabled)("%s：状态正确且有非空原因", (_name, skill, ctx, kind) => {
    const s = skillKeyState(skill, { ...CTX, ...ctx });
    expect(s.kind).toBe(kind);
    expect(s.reason?.length ?? 0).toBeGreaterThan(0);
  });

  it("冷却原因带向上取整的剩余秒数", () => {
    expect(skillKeyState({ ...SKILL, cooldownLeftMs: 2300 }, CTX).reason).toBe(th("loc.ui.hud.skill.cooldown", { seconds: 3 }));
  });

  it("网络锁定的原因就是 skillLockReason 的文案", () => {
    expect(skillKeyState(SKILL, { ...CTX, net: "down" }).reason).toBe(th("loc.ui.hud.skill.net_locked"));
  });

  it("等待服务端结果：只有被提交的那个键处于 pending，别的键不受影响", () => {
    expect(skillKeyState(SKILL, { ...CTX, pendingSkillId: "qmj_a1" })).toEqual({ kind: "pending" });
    expect(skillKeyState(SKILL, { ...CTX, pendingSkillId: "qmj_a2" }).kind).toBe("ready");
  });

  it("安全区：只禁用攻击技能（与服务端口径一致：有命中形状或指定目标），非攻击技能照常可用", () => {
    expect(skillKeyState({ ...SKILL, offensive: false }, { ...CTX, inSafeZone: true }).kind).toBe("ready");
    expect(skillKeyState(SKILL, { ...CTX, inSafeZone: true }).reason).toBe(th("loc.ui.hud.skill.safe_zone"));
  });

  // P2-C12：被控时技能键显示“被控”（控制种类取服务端状态，见 world/control-state.ts）。硬控所有键都被控；
  // 沉默只禁技能键，普攻照常；缴械只禁普攻；定身、击退不影响出手。
  it("被控：硬控全部键、沉默只禁技能、缴械只禁普攻，原因写“被控”；定身与击退不禁", () => {
    const basic: HudSkill = { ...SKILL, skillId: "qmj_basic", slot: "basic" };
    const reason = th("loc.ui.hud.skill.controlled");
    expect(skillKeyState(SKILL, { ...CTX, control: "hard" })).toEqual({ kind: "controlled", reason });
    expect(skillKeyState(basic, { ...CTX, control: "hard" }).kind).toBe("controlled");
    expect(skillKeyState(SKILL, { ...CTX, control: "silence" }).kind).toBe("controlled");
    expect(skillKeyState(basic, { ...CTX, control: "silence" }).kind).toBe("ready");
    expect(skillKeyState(basic, { ...CTX, control: "disarm" }).kind).toBe("controlled");
    expect(skillKeyState(SKILL, { ...CTX, control: "disarm" }).kind).toBe("ready");
    expect(skillKeyState(SKILL, { ...CTX, control: "root" }).kind).toBe("ready");
    expect(skillKeyState(SKILL, { ...CTX, control: "knockback" }).kind).toBe("ready");
    // 倒下优先于被控；被控优先于安全区、冷却等。
    expect(skillKeyState(SKILL, { ...CTX, control: "hard", alive: false }).kind).toBe("dead");
    expect(skillKeyState({ ...SKILL, cooldownLeftMs: 3000 }, { ...CTX, control: "hard", inSafeZone: true }).kind).toBe("controlled");
  });

  it("多个限制同时存在时，按未解锁、网络、倒下、安全区、等待、动作锁定、冷却、缺目标、超距、资源的顺序给原因", () => {
    const all: HudSkill = { ...SKILL, unlocked: false, cooldownLeftMs: 1000, resourceShort: true, outOfRange: true, noTarget: true };
    expect(skillKeyState(all, { ...CTX, net: "down", casting: true, alive: false }).kind).toBe("locked");
    expect(skillKeyState({ ...all, unlocked: true }, { ...CTX, net: "down", casting: true, alive: false }).kind).toBe("net-locked");
    expect(skillKeyState({ ...all, unlocked: true }, { ...CTX, casting: true, alive: false, inSafeZone: true }).kind).toBe("dead");
    expect(skillKeyState({ ...all, unlocked: true }, { ...CTX, casting: true, inSafeZone: true }).kind).toBe("safe-zone");
    expect(skillKeyState({ ...all, unlocked: true }, { ...CTX, casting: true }).kind).toBe("action-locked");
    expect(skillKeyState({ ...all, unlocked: true }, CTX).kind).toBe("cooldown");
    expect(skillKeyState({ ...all, unlocked: true, cooldownLeftMs: 0 }, CTX).kind).toBe("no-target");
    expect(skillKeyState({ ...all, unlocked: true, cooldownLeftMs: 0, noTarget: false }, CTX).kind).toBe("out-of-range");
    expect(skillKeyState({ ...all, unlocked: true, cooldownLeftMs: 0, noTarget: false, outOfRange: false }, CTX).kind).toBe("no-resource");
  });
});

// C12 客户端预备（总指挥 2026-12-26）：二段释放、条件技能、友方目标（字段按草案，生成代码到了只做接线）。
describe("技能键状态：C12 二段释放、条件、友方目标", () => {
  it("二段窗口开着：可再次释放（能按），原因写剩余秒数；冷却从窗口结束才算，窗口开着时不显示冷却", () => {
    const s = skillKeyState({ ...SKILL, recastLeftMs: 2300, recastTotalMs: 4000, cooldownLeftMs: 3000 }, CTX);
    expect(s.kind).toBe("recast");
    expect(s.reason).toBe(th("loc.ui.hud.skill.recast", { seconds: 3 }));
    expect(isCastable(s)).toBe(true);
  });

  it("二段窗口开着但被控、倒下、动作锁定：照旧不可用（这些优先）", () => {
    const open = { ...SKILL, recastLeftMs: 2000, recastTotalMs: 4000 };
    expect(skillKeyState(open, { ...CTX, control: "hard" }).kind).toBe("controlled");
    expect(skillKeyState(open, { ...CTX, alive: false }).kind).toBe("dead");
    expect(skillKeyState(open, { ...CTX, casting: true }).kind).toBe("action-locked");
  });

  it("条件不满足：禁用，原因用世界侧拼好的文案；冷却、没有目标、超距优先", () => {
    const need = { ...SKILL, conditionReason: "需要目标带有破绽（1 层）" };
    expect(skillKeyState(need, CTX)).toEqual({ kind: "condition", reason: "需要目标带有破绽（1 层）" });
    expect(skillKeyState({ ...need, cooldownLeftMs: 1000 }, CTX).kind).toBe("cooldown");
    expect(skillKeyState({ ...need, outOfRange: true }, CTX).kind).toBe("out-of-range");
    expect(skillKeyState({ ...need, resourceShort: true }, CTX).kind).toBe("condition");
    expect(isCastable(skillKeyState(need, CTX))).toBe(false);
  });

  it("友方技能没有友方目标：原因写需要友方目标；敌方技能选中友方：需要敌方目标", () => {
    expect(skillKeyState({ ...SKILL, noTarget: true, targetBlock: "need_ally" }, CTX)).toEqual({ kind: "no-target", reason: th("loc.ui.hud.skill.need_ally") });
    expect(skillKeyState({ ...SKILL, noTarget: true, targetBlock: "need_enemy" }, CTX)).toEqual({ kind: "no-target", reason: th("loc.ui.hud.skill.need_enemy") });
  });

  it("ready 与 recast 可按，其余不可按", () => {
    expect(isCastable({ kind: "ready" })).toBe(true);
    expect(isCastable({ kind: "cooldown", reason: "x" })).toBe(false);
    expect(isCastable({ kind: "pending" })).toBe(false);
  });
});
