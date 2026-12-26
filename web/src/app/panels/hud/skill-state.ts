// 技能键状态的纯函数：把“冷却、资源、距离、动作锁定、网络”等事实合成一个状态加原因。
// 这些都只是界面提示，能不能施放最终由服务端判定（服务端拒绝时原因随 SkillFailure 回来）。
import { th } from "../../../i18n/hud";
import { skillLockReason } from "./hud-model";
import type { HudControlKind, NetLevel } from "./hud-types";
import type { HudSkill, SkillKeyState } from "./skill-types";

export interface SkillStateContext {
  readonly net: NetLevel;
  readonly casting: boolean;
  readonly pendingSkillId: string | null;
  readonly alive: boolean;
  /** 自己在安全区内（服务端下发）。 */
  readonly inSafeZone: boolean;
  /** 身上最重的控制（服务端状态，world/control-state.ts）；没有为 null 或不给。 */
  readonly control?: HudControlKind | null;
}

/** 这种控制下这个键出不了手：硬控全部、沉默只禁技能、缴械只禁普攻；定身、击退不影响出手（P2-C12）。 */
function blockedByControl(skill: HudSkill, control: HudControlKind | null | undefined): boolean {
  if (control === "hard") return true;
  if (control === "silence") return skill.slot !== "basic";
  if (control === "disarm") return skill.slot === "basic";
  return false;
}

const MS_PER_S = 1000;

const TARGET_BLOCK_KEY = {
  none: "loc.ui.hud.skill.no_target",
  need_ally: "loc.ui.hud.skill.need_ally",
  need_enemy: "loc.ui.hud.skill.need_enemy",
} as const;

/** 这个状态下按键会提交施放：就绪，或二段窗口开着。 */
export const isCastable = (s: SkillKeyState): boolean => s.kind === "ready" || s.kind === "recast";

export function skillKeyState(skill: HudSkill, ctx: SkillStateContext): SkillKeyState {
  if (!skill.unlocked) return { kind: "locked", reason: th("loc.ui.hud.skill.locked") };
  const net = skillLockReason(ctx.net);
  if (net !== undefined) return { kind: "net-locked", reason: net };
  if (!ctx.alive) return { kind: "dead", reason: th("loc.ui.hud.skill.dead") };
  if (blockedByControl(skill, ctx.control)) return { kind: "controlled", reason: th("loc.ui.hud.skill.controlled") };
  if (ctx.inSafeZone && skill.offensive) return { kind: "safe-zone", reason: th("loc.ui.hud.skill.safe_zone") };
  if (ctx.pendingSkillId === skill.skillId) return { kind: "pending" };
  if (ctx.casting) return { kind: "action-locked", reason: th("loc.ui.hud.skill.action_locked") };
  // 二段窗口开着时可再次释放；这一段的冷却从窗口结束才算，窗口开着不显示冷却（P2-C12）。
  const recast = skill.recastLeftMs ?? 0;
  if (recast > 0) return { kind: "recast", reason: th("loc.ui.hud.skill.recast", { seconds: Math.ceil(recast / MS_PER_S) }) };
  if (skill.cooldownLeftMs > 0) {
    return { kind: "cooldown", reason: th("loc.ui.hud.skill.cooldown", { seconds: Math.ceil(skill.cooldownLeftMs / MS_PER_S) }) };
  }
  if (skill.noTarget) return { kind: "no-target", reason: th(TARGET_BLOCK_KEY[skill.targetBlock ?? "none"]) };
  if (skill.outOfRange) return { kind: "out-of-range", reason: th("loc.ui.hud.skill.out_of_range") };
  if (skill.conditionReason) return { kind: "condition", reason: skill.conditionReason };
  if (skill.resourceShort) return { kind: "no-resource", reason: th("loc.ui.hud.skill.no_resource") };
  return { kind: "ready" };
}
