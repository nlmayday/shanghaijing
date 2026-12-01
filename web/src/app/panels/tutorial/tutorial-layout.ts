// 新手引导覆盖层的布局（设计单位，与 HUD 同一套 1280×720 基准，见 hud-layout.ts）。
// 高亮框直接取 HUD 元素在 HUD_LAYOUT 里的格子，所以 HUD 改布局时高亮跟着走；覆盖层自己的提示条与移动提示另列在这里。
// 这些格子只在教学期间出现（相当于 HUD 的 transient 格），不计入 HUD 常态遮挡检查。
import type { HudElement } from "../hud/hud-elements";
import { rectById, type HudRect } from "../hud/hud-layout";

/** 提示条：目标框与断线横幅下方居中，高度随文字。 */
export const HINT_RECT: HudRect = { id: "tutorial-hint", anchor: "top-center", x: 0, y: 156, w: 480, h: 0, interactive: true };

/** PC 的移动提示（手机上是摇杆的位置）：技能栏左边、贴底。x 是相对屏幕中线的偏移。 */
export const MOVE_RECT: HudRect = { id: "tutorial-move", anchor: "bottom-center", x: -368, y: 16, w: 180, h: 72, interactive: false };

/** 世界目标光圈的半径（设计单位）。真实光圈由世界层画在地面上，这里只是屏幕上的高亮圈。 */
export const MARKER_RADIUS = 36;

const SKILL_FIRST = "skill-1";
const SKILL_LAST = "skill-8";

/** 门派技能键 1–8 合成一个框。 */
function skillsRect(): HudRect {
  const first = rectById(SKILL_FIRST);
  const last = rectById(SKILL_LAST);
  return { id: "skills", anchor: first.anchor, x: (first.x + last.x) / 2, y: first.y, w: last.x - first.x + first.w, h: first.h, interactive: false };
}

/** HUD 元素对应的高亮格。 */
export function highlightRect(element: HudElement): HudRect {
  return element === "skills" ? skillsRect() : rectById(element);
}

/** 箭头方向：框在屏幕上半部（上边锚定）时箭头在框下方朝上指，在下半部时在框上方朝下指。 */
export function arrowDir(rect: HudRect): "up" | "down" {
  return rect.anchor.startsWith("top") ? "up" : "down";
}
