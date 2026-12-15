// 技能指向的换算：HUD 的屏幕拖拽、键盘加鼠标指向，都整理成世界方向与满程比例；预览几何也在这里取。
import type { SkillAimInput } from "../../app/panels/hud/skill-types";
import { aimGeometry, type AimGeometry, type Pt } from "../scene/aim-geometry";
import type { SkillDisplay } from "../skill-display";
import { worldDirOf } from "./aim-dir";
import type { WorldAimInput } from "./skill-input";

const NO_AIM: WorldAimInput = { dir: null, fraction: 0 };

export function toWorldAim(aim: SkillAimInput): WorldAimInput {
  if (aim.kind === "quick") return NO_AIM;
  const dir = worldDirOf(aim.dxPx, aim.dyPx);
  return dir === null ? NO_AIM : { dir, fraction: aim.fraction };
}

/** 键盘施放时用鼠标最后的位置指向：方向从自己指向鼠标，比例按施放距离折算（封顶 1）。 */
export function keyboardAim(pointer: Pt | null, origin: Pt, rangeM: number): WorldAimInput {
  if (pointer === null) return NO_AIM;
  const dx = pointer.x - origin.x;
  const dy = pointer.y - origin.y;
  const len = Math.hypot(dx, dy);
  if (len === 0) return NO_AIM;
  return { dir: { x: dx / len, y: dy / len }, fraction: rangeM > 0 ? Math.min(1, len / rangeM) : 1 };
}

/**
 * HUD 释放（点技能图标或拖拽）换算成世界指向：拖拽按拖拽方向；点图标的快速释放取鼠标最后在画面上的地面点，
 * 与按键释放一致，可以往身后放（2026-12-15 用户试玩反馈）；没有鼠标位置才不带方向，由施放逻辑退回朝目标或朝向。
 */
export function hudCastAim(aim: SkillAimInput, pointer: Pt | null, origin: Pt, rangeM: number): WorldAimInput {
  return aim.kind === "quick" ? keyboardAim(pointer, origin, rangeM) : toWorldAim(aim);
}

/** 指向预览的几何：落点类技能的形状画在落点上，其余画在自己脚下；没有方向或单体技能不画。 */
export function previewGeometry(display: SkillDisplay, origin: Pt, aim: WorldAimInput): AimGeometry | null {
  if (aim.dir === null) return null;
  const ground: Pt | null =
    display.aimKind === "ground"
      ? { x: origin.x + aim.dir.x * display.rangeM * aim.fraction, y: origin.y + aim.dir.y * display.rangeM * aim.fraction }
      : null;
  return aimGeometry(display.shape, origin, aim.dir, ground);
}
