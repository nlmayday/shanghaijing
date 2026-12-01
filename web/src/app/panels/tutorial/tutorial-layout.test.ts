import { describe, expect, it } from "vitest";
import { HUD_LAYOUT, type HudRect } from "../hud/hud-layout";
import { HINT_RECT, MOVE_RECT } from "./tutorial-layout";

// 总指挥裁决：提示条放到技能栏上方、底部居中，不压角色前方视野；中央 60% 不放常驻元素。
const VIEW = { w: 1280, h: 720 } as const;
const CENTER_MARGIN = 0.2;

/** bottom-center 格子在屏幕上的范围（设计单位，y 向下）。 */
function box(r: HudRect): { left: number; right: number; top: number; bottom: number } {
  const left = VIEW.w / 2 + r.x - r.w / 2;
  return { left, right: left + r.w, top: VIEW.h - r.y - r.h, bottom: VIEW.h - r.y };
}

const overlaps = (a: HudRect, b: HudRect): boolean => {
  const p = box(a);
  const q = box(b);
  return p.left < q.right && q.left < p.right && p.top < q.bottom && q.top < p.bottom;
};

describe("教学提示条的位置", () => {
  it("底部居中，在技能栏上方", () => {
    expect(HINT_RECT.anchor).toBe("bottom-center");
    expect(HINT_RECT.x).toBe(0);
    const bar = HUD_LAYOUT.filter((r) => r.id.startsWith("skill-") && r.id !== "skill-cancel");
    for (const slot of bar) expect(box(HINT_RECT).bottom, slot.id).toBeLessThanOrEqual(box(slot).top);
  });

  it("不进入屏幕中央 60% 区域", () => {
    expect(box(HINT_RECT).top).toBeGreaterThanOrEqual(VIEW.h * (1 - CENTER_MARGIN));
  });

  it("不压移动提示卡", () => {
    expect(overlaps(HINT_RECT, MOVE_RECT)).toBe(false);
  });
});
