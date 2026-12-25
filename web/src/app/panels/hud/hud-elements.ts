// HUD 可单独显示或隐藏的元素（P2-C09 强制教学：每一步只显示该步需要的元素，02_requirements/14 §7.2）。
// 断线横幅、被顶号、死亡界面不在名单里：它们说明的是连接与生死，任何时候都显示。
// bag：只放出系统按钮里的背包（强制教学第 3 步，后端 2026-12-25）；settings 放出整排系统按钮。
// chat、exp（聊天框、经验条，DEC-2026-167）先进客户端名单，教学 schema 的枚举随后由后端补上（总指挥 2026-12-02 裁决）。
export const HUD_ELEMENTS = ["self", "self-status", "safe-zone", "quest-tracker", "target", "target-cycle", "minimap", "settings", "recall", "net", "skill-basic", "skills", "loot", "chat", "exp", "bag"] as const;

export type HudElement = (typeof HUD_ELEMENTS)[number];

/** 白名单判断：不给名单时全部显示（现有行为不变）。 */
export function hudShows(visible: readonly HudElement[] | undefined, element: HudElement): boolean {
  return visible === undefined || visible.includes(element);
}
