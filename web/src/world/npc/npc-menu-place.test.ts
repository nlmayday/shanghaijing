// NPC 菜单打开在 NPC 旁边（总指挥 2026-12-08），放在 NPC 背离玩家人物的一侧，不压住自己的人物（总指挥 2026-12-26）：
// 人物在屏幕中心；NPC 在人物右边就放 NPC 右侧，在左边就放左侧；这一侧放不下换另一侧；仍压住人物时挪到人物的另一边。
// 竖向以 NPC 上身为中心，夹在视口内。菜单可以拖。
import { describe, expect, it } from "vitest";
import { npcMenuOrigin } from "./npc-menu-place";

const view = { width: 1920, height: 1080 };
const menu = { width: 320, height: 240 };
const GAP = 48;
const SELF = { x: 960, y: 540 };
const SELF_HALF_W = 40;
const SELF_H = 120;

/** 菜单矩形压住人物（脚下 SELF，向上 SELF_H，左右各 SELF_HALF_W）。 */
const coversSelf = (o: { x: number; y: number }, m = menu): boolean =>
  o.x < SELF.x + SELF_HALF_W && o.x + m.width > SELF.x - SELF_HALF_W && o.y < SELF.y && o.y + m.height > SELF.y - SELF_H;

describe("NPC 菜单的落点", () => {
  it("NPC 在人物右边：放 NPC 右侧，留出间距；竖向以 NPC 为中心", () => {
    expect(npcMenuOrigin({ x: 1200, y: 500 }, menu, view, GAP)).toEqual({ x: 1248, y: 380 });
  });

  it("NPC 在人物左边：放 NPC 左侧，不压住人物", () => {
    const o = npcMenuOrigin({ x: 900, y: 500 }, menu, view, GAP);
    expect(o).toEqual({ x: 532, y: 380 });
    expect(coversSelf(o ?? { x: 0, y: 0 })).toBe(false);
  });

  it("背离一侧放不下时换另一侧", () => {
    expect(npcMenuOrigin({ x: 1700, y: 500 }, menu, view, GAP)).toEqual({ x: 1332, y: 380 });
    expect(npcMenuOrigin({ x: 200, y: 500 }, menu, view, GAP)).toEqual({ x: 248, y: 380 });
  });

  it("换到另一侧后仍压住人物（菜单很宽）：挪到人物的另一边", () => {
    const wide = { width: 600, height: 300 };
    const o = npcMenuOrigin({ x: 1500, y: 540 }, wide, view, GAP);
    expect(o).not.toBeNull();
    expect(coversSelf(o ?? { x: 0, y: 0 }, wide)).toBe(false);
  });

  it("上下超出视口时夹回视口内", () => {
    expect(npcMenuOrigin({ x: 1200, y: 40 }, menu, view, GAP)?.y).toBe(0);
    expect(npcMenuOrigin({ x: 1200, y: 1070 }, menu, view, GAP)?.y).toBe(840);
  });

  it("给了下沿（技能栏上方）时底边不越过它（总指挥 2026-12-28：1280 下不压技能栏）", () => {
    const small = { width: 1280, height: 720 };
    const o = npcMenuOrigin({ x: 700, y: 650 }, { width: 560, height: 360 }, small, GAP, 591);
    expect((o?.y ?? 0) + 360).toBeLessThanOrEqual(591);
  });

  it("NPC 不在屏幕上（null）时不给落点，由调用方用默认位置", () => {
    expect(npcMenuOrigin(null, menu, view, GAP)).toBeNull();
  });
});
