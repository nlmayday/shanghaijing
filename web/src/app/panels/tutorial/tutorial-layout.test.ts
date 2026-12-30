import { readFileSync } from "node:fs";
import { fileURLToPath } from "node:url";
import { describe, expect, it } from "vitest";
import { BOSS_LOW_CLEAR_PX, HUD_GAP_PX, HUD_LAYOUT, placeRects, type HudRect } from "../hud/hud-layout";
import { HUD_ELEMENTS } from "../hud/hud-elements";
import { HINT_RECT, HINT_Y_BELOW_BOSS, HINT_Y_BELOW_LOW_BOSS, MOVE_RECT, highlightRect } from "./tutorial-layout";

// 总指挥 2026-12-02 裁决：提示条在屏幕上方中央、目标框下方，整体在顶部 20% 以内（DEC-2026-167 后底部放不下）。
const VIEW = { w: 1280, h: 720 } as const;
const CENTER_MARGIN = 0.2;

const placeOne = (r: HudRect): { left: number; right: number; top: number; bottom: number } => placeRects([r], VIEW.w, VIEW.h)[0]!;

const overlaps = (a: HudRect, b: HudRect): boolean => {
  const p = placeOne(a);
  const q = placeOne(b);
  return p.left < q.right && q.left < p.right && p.top < q.bottom && q.top < p.bottom;
};

describe("教学提示条的位置（总指挥 2026-12-02 裁决：屏幕上方中央、目标框下方）", () => {
  const top = placeOne;

  it("顶部居中，在目标框下方，高度 52，整体在屏幕顶部 20% 以内", () => {
    expect(HINT_RECT.anchor).toBe("top-center");
    expect(HINT_RECT.x).toBe(0);
    expect(HINT_RECT.h).toBe(52);
    const target = HUD_LAYOUT.find((r) => r.id === "target")!;
    expect(top(HINT_RECT).top).toBeGreaterThanOrEqual(target.y + target.h);
    expect(top(HINT_RECT).bottom).toBeLessThanOrEqual(VIEW.h * CENTER_MARGIN);
  });

  it("不压常驻 HUD 元素", () => {
    const placed = placeRects(HUD_LAYOUT.filter((r) => r.transient !== true), VIEW.w, VIEW.h);
    const hint = top(HINT_RECT);
    for (const r of placed) expect(hint.left < r.right && r.left < hint.right && hint.top < r.bottom && r.top < hint.bottom, r.id).toBe(false);
  });

  // 实测 2026-12-25：教学中途部署，“有新版本”横幅压在提示条上。断线与新版本横幅要和提示条同时看得到。
  it("不压断线、新版本横幅", () => {
    expect(overlaps(HINT_RECT, HUD_LAYOUT.find((r) => r.id === "net-banner")!)).toBe(false);
  });

  it("不压移动提示卡", () => {
    expect(overlaps(HINT_RECT, MOVE_RECT)).toBe(false);
  });
});

// 实测 2026-12-25：强制教学第 3 步高亮 loot，布局里没有叫 loot 的框，抛错把整个世界页弄崩了。
describe("高亮框：服务端可能下发的每个 HUD 元素都有框", () => {
  it.each(HUD_ELEMENTS.map((e) => [e]))("%s", (element) => {
    expect(() => highlightRect(element)).not.toThrow();
  });
});

// 总指挥 2026-12-30：打首领时提示条压住首领条（名字与血条）。首领条在时提示条让到它下沿以下；首领条下移时跟着再往下。
describe("提示条给首领条让位", () => {
  const boss = HUD_LAYOUT.find((r) => r.id === "boss-bar")!;

  it("首领条在默认位置：提示条移到首领条下沿以下，不重叠", () => {
    expect(overlaps(HINT_RECT, boss)).toBe(true);
    const moved = { ...HINT_RECT, y: HINT_Y_BELOW_BOSS };
    expect(overlaps(moved, boss)).toBe(false);
    expect(HINT_Y_BELOW_BOSS).toBe(boss.y + boss.h + HUD_GAP_PX);
  });

  it("首领条下移（为目标状态格让位）：提示条让到下移后的首领条以下", () => {
    expect(HINT_Y_BELOW_LOW_BOSS).toBe(BOSS_LOW_CLEAR_PX);
    expect(HINT_Y_BELOW_LOW_BOSS).toBeGreaterThan(HINT_Y_BELOW_BOSS);
  });

  it("样式：有首领条时用让位后的 y", () => {
    const css = readFileSync(fileURLToPath(new URL("./tutorial.css", import.meta.url)), "utf8");
    expect(css).toMatch(/:has\(\[data-testid="hud-slot-boss-bar"\]\)[^{]*\.tutorial-slot[^{]*\{[^}]*top:\s*calc\(var\(--hy-boss\)/u);
    expect(css).toMatch(/:has\(\[data-boss-low="true"\]\)[^{]*\.tutorial-slot[^{]*\{[^}]*top:\s*calc\(var\(--hy-boss-low\)/u);
  });
});
