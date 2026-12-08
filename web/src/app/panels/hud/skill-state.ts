// 技能键状态的纯函数：把“冷却、资源、距离、动作锁定、网络”等事实合成一个状态加原因。
// 这些都只是界面提示，能不能施放最终由服务端判定（服务端拒绝时原因随 SkillFailure 回来）。
import { th } from "../../../i18n/hud";
import { skillLockReason } from "./hud-model";
import type { NetLevel } from "./hud-types";
import type { HudSkill, SkillKeyState } from "./skill-types";

export interface SkillStateContext {
  readonly net: NetLevel;
  readonly casting: boolean;
  readonly pendingSkillId: string | null;
  readonly alive: boolean;
  /** 自己在安全区内（服务端下发）。 */
  readonly inSafeZone: boolean;
}

const MS_PER_S = 1000;

export function skillKeyState(skill: HudSkill, ctx: SkillStateContext): SkillKeyState {
  if (!skill.unlocked) return { kind: "locked", reason: th("loc.ui.hud.skill.locked") };
  const net = skillLockReason(ctx.net);
  if (net !== undefined) return { kind: "net-locked", reason: net };
  if (!ctx.alive) return { kind: "dead", reason: th("loc.ui.hud.skill.dead") };
  if (ctx.inSafeZone && skill.offensive) return { kind: "safe-zone", reason: th("loc.ui.hud.skill.safe_zone") };
  if (ctx.pendingSkillId === skill.skillId) return { kind: "pending" };
  if (ctx.casting) return { kind: "action-locked", reason: th("loc.ui.hud.skill.action_locked") };
  if (skill.cooldownLeftMs > 0) {
    return { kind: "cooldown", reason: th("loc.ui.hud.skill.cooldown", { seconds: Math.ceil(skill.cooldownLeftMs / MS_PER_S) }) };
  }
  if (skill.noTarget) return { kind: "no-target", reason: th("loc.ui.hud.skill.no_target") };
  if (skill.outOfRange) return { kind: "out-of-range", reason: th("loc.ui.hud.skill.out_of_range") };
  if (skill.resourceShort) return { kind: "no-resource", reason: th("loc.ui.hud.skill.no_resource") };
  return { kind: "ready" };
}
