// 新手引导覆盖层的布局（设计单位，与 HUD 同一套 1280×720 基准，见 hud-layout.ts）。
// 高亮框直接取 HUD 元素在 HUD_LAYOUT 里的格子，所以 HUD 改布局时高亮跟着走；覆盖层自己的提示条与移动提示另列在这里。
// 这些格子只在教学期间出现（相当于 HUD 的 transient 格），不计入 HUD 常态遮挡检查。
import type { HudElement } from "../hud/hud-elements";
import { BOSS_LOW_CLEAR_PX, HUD_GAP_PX, rectById, type HudRect } from "../hud/hud-layout";

/**
 * 提示条：屏幕上方中央、目标框下方，整体在顶部 20% 以内（总指挥 2026-12-02 裁决：DEC-2026-167 后底部双排技能底座上方放不下）。
 * 宽度让开左侧的自身框面板与右侧的小地图按钮列。
 */
export const HINT_RECT: HudRect = { id: "tutorial-hint", anchor: "top-center", x: 0, y: 80, w: 560, h: 52, interactive: true };

/** 首领条出现时提示条让到它下沿以下（总指挥 2026-12-30：打首领时提示条压住首领名字和血条）。 */
export const HINT_Y_BELOW_BOSS: number = (() => {
  const boss = rectById("boss-bar");
  return boss.y + boss.h + HUD_GAP_PX;
})();

/** 首领条为目标状态格下移时，提示条让到下移后的首领条以下。 */
export const HINT_Y_BELOW_LOW_BOSS: number = BOSS_LOW_CLEAR_PX;

/** PC 的移动提示：左侧任务追踪与聊天框之间（DEC-2026-167 后技能底座左边是聊天框）。x 是相对屏幕中线的偏移。 */
export const MOVE_RECT: HudRect = { id: "tutorial-move", anchor: "bottom-center", x: -506, y: 162, w: 180, h: 72, interactive: false };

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
/** HUD 元素 ID 与布局框 ID 不同名的几个（状态条算在自身框里；拾取列表的框叫 loot-list；背包是系统按钮 sys-bag）。 */
const RECT_ID: Readonly<Partial<Record<HudElement, string>>> = { "self-status": "self", loot: "loot-list", bag: "sys-bag" };

export function highlightRect(element: HudElement): HudRect {
  if (element === "skills") return skillsRect();
  return rectById(RECT_ID[element] ?? element);
}

/** 箭头方向：框在屏幕上半部（上边锚定）时箭头在框下方朝上指，在下半部时在框上方朝下指。 */
export function arrowDir(rect: HudRect): "up" | "down" {
  return rect.anchor.startsWith("top") ? "up" : "down";
}
