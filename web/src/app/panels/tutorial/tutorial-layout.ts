// 新手引导覆盖层的布局（设计单位，与 HUD 同一套 1280×720 基准，见 hud-layout.ts）。
// 高亮框直接取 HUD 元素在 HUD_LAYOUT 里的格子，所以 HUD 改布局时高亮跟着走；覆盖层自己的提示条与移动提示另列在这里。
// 这些格子只在教学期间出现（相当于 HUD 的 transient 格），不计入 HUD 常态遮挡检查。
import type { HudElement } from "../hud/hud-elements";
import { rectById, type HudRect } from "../hud/hud-layout";

/**
 * 提示条：底部居中、技能底座上方（总指挥对 P2-C09 的裁决：不压角色前方视野，中央 60% 不放常驻元素）。
 * DEC-2026-167 双排技能底座顶在离下边 108 处，到中央区域下沿（离下边 144）只剩 36：h 是这段的最大高度，上沿正好在中央区域之下。
 */
export const HINT_RECT: HudRect = { id: "tutorial-hint", anchor: "bottom-center", x: 0, y: 110, w: 720, h: 34, interactive: true };

/** PC 的移动提示：左侧任务追踪与聊天框之间（DEC-2026-167 后技能底座左边是聊天框）。x 是相对屏幕中线的偏移。 */
export const MOVE_RECT: HudRect = { id: "tutorial-move", anchor: "bottom-center", x: -506, y: 174, w: 180, h: 72, interactive: false };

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

/** HUD 元素对应的高亮格：增益图标并进了自身框（DEC-2026-167），高亮自身框。 */
export function highlightRect(element: HudElement): HudRect {
  if (element === "skills") return skillsRect();
  return rectById(element === "self-status" ? "self" : element);
}

/** 箭头方向：框在屏幕上半部（上边锚定）时箭头在框下方朝上指，在下半部时在框上方朝下指。 */
export function arrowDir(rect: HudRect): "up" | "down" {
  return rect.anchor.startsWith("top") ? "up" : "down";
}
