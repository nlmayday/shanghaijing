// NPC 菜单打开在 NPC 旁边（总指挥 2026-12-08）：默认在 NPC 右侧，竖向以 NPC 上身为中心；右边放不下放左侧；夹在视口内。
import { describe, expect, it } from "vitest";
import { npcMenuOrigin } from "./npc-menu-place";

const view = { width: 1920, height: 1080 };
const menu = { width: 320, height: 240 };
const GAP = 48;

describe("NPC 菜单的落点", () => {
  it("在 NPC 右侧，留出间距；竖向以 NPC 为中心", () => {
    expect(npcMenuOrigin({ x: 900, y: 500 }, menu, view, GAP)).toEqual({ x: 948, y: 380 });
  });

  it("右边放不下时放左侧", () => {
    expect(npcMenuOrigin({ x: 1700, y: 500 }, menu, view, GAP)).toEqual({ x: 1332, y: 380 });
  });

  it("上下超出视口时夹回视口内", () => {
    expect(npcMenuOrigin({ x: 900, y: 40 }, menu, view, GAP)?.y).toBe(0);
    expect(npcMenuOrigin({ x: 900, y: 1070 }, menu, view, GAP)?.y).toBe(840);
  });

  it("NPC 不在屏幕上（null）时不给落点，由调用方用默认位置", () => {
    expect(npcMenuOrigin(null, menu, view, GAP)).toBeNull();
  });
});
