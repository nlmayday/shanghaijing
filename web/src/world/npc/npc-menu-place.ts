// NPC 菜单打开在 NPC 旁边（总指挥 2026-12-08）：默认放在 NPC 右侧、竖向以 NPC 为中心；右边放不下放左侧；夹在视口内。
// 坐标都是窗口像素（菜单在 HUD 层里，1 单位 = 1 像素）。

export interface Point {
  readonly x: number;
  readonly y: number;
}

export interface Size {
  readonly width: number;
  readonly height: number;
}

const clamp = (v: number, lo: number, hi: number): number => Math.min(Math.max(v, lo), Math.max(lo, hi));

/** NPC 在屏幕上的位置 → 菜单左上角；NPC 不在屏幕上时为 null（调用方用默认落点）。gap 是菜单与 NPC 的水平间距。 */
export function npcMenuOrigin(npc: Point | null, menu: Size, view: Size, gap: number): Point | null {
  if (npc === null) return null;
  const right = npc.x + gap;
  const x = right + menu.width <= view.width ? right : npc.x - gap - menu.width;
  return { x: Math.round(clamp(x, 0, view.width - menu.width)), y: Math.round(clamp(npc.y - menu.height / 2, 0, view.height - menu.height)) };
}
