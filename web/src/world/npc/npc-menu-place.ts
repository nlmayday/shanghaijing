// NPC 菜单打开在 NPC 旁边（总指挥 2026-12-08），放在 NPC 背离玩家人物的一侧，不压住自己的人物（总指挥 2026-12-26）：
// 人物在屏幕中心（镜头跟随）；这一侧放不下换另一侧；仍压住人物时挪到人物的另一边。竖向以 NPC 为中心，夹在视口内。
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

/** 人物在屏幕上占的范围（像素）：脚下在屏幕中心，左右各 SELF_HALF_W_PX，向上 SELF_H_PX。界面几何，不是玩法数值。 */
const SELF_HALF_W_PX = 40;
const SELF_H_PX = 120;

interface Box {
  readonly left: number;
  readonly right: number;
  readonly top: number;
  readonly bottom: number;
}

const overlaps = (x: number, y: number, menu: Size, b: Box): boolean => x < b.right && x + menu.width > b.left && y < b.bottom && y + menu.height > b.top;

/**
 * NPC 在屏幕上的位置 → 菜单左上角；NPC 不在屏幕上时为 null（调用方用默认落点）。gap 是菜单与 NPC 的水平间距；
 * bottom 是菜单底边的下限（技能栏上沿，总指挥 2026-12-28：1280 下不压技能栏），不给按视口底。
 */
export function npcMenuOrigin(npc: Point | null, menu: Size, view: Size, gap: number, bottom: number = view.height): Point | null {
  if (npc === null) return null;
  const self = { x: view.width / 2, y: view.height / 2 };
  const selfBox: Box = { left: self.x - SELF_HALF_W_PX, right: self.x + SELF_HALF_W_PX, top: self.y - SELF_H_PX, bottom: self.y };
  const rightOfNpc = npc.x + gap;
  const leftOfNpc = npc.x - gap - menu.width;
  const fitsRight = rightOfNpc + menu.width <= view.width;
  const fitsLeft = leftOfNpc >= 0;
  const awayRight = npc.x >= self.x;
  let x = awayRight ? (fitsRight ? rightOfNpc : leftOfNpc) : fitsLeft ? leftOfNpc : rightOfNpc;
  const y = clamp(npc.y - menu.height / 2, 0, bottom - menu.height);
  x = clamp(x, 0, view.width - menu.width);
  if (overlaps(x, y, menu, selfBox)) {
    // 挪到人物另一边：NPC 在右就放人物左边，反之放右边；放不下就放能放下的那边。
    const leftOfSelf = selfBox.left - gap - menu.width;
    const rightOfSelf = selfBox.right + gap;
    const preferLeft = awayRight ? leftOfSelf >= 0 : rightOfSelf + menu.width > view.width;
    x = clamp(preferLeft ? leftOfSelf : rightOfSelf, 0, view.width - menu.width);
  }
  return { x: Math.round(x), y: Math.round(y) };
}
