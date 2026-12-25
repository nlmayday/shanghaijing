import { readFileSync } from "node:fs";
import { fileURLToPath } from "node:url";
import { describe, expect, it } from "vitest";
import { HUD_LAYOUT, placeRects } from "../app/panels/hud/hud-layout";
import { debugPanelBox, debugPanelVars } from "./debug-layout";

// PC 优先（P1-C18）：面板与 HUD 同在 1280×720 设计单位里（data-viewport="hud-pc"）；手机摇杆区的规则随手机布局放到 P9。
const VIEWPORTS = [
  { name: "1280×720", w: 1280, h: 720 },
  { name: "1707×720（21:9）", w: 1707, h: 720 },
] as const;

const overlaps = (
  a: { left: number; top: number; right: number; bottom: number },
  b: { left: number; top: number; right: number; bottom: number },
): boolean => a.left < b.right && b.left < a.right && a.top < b.bottom && b.top < a.bottom;

describe("调试面板布局（顶部、目标切换按钮右边，与 HUD 互不重叠；DEC-2026-167 后左下是聊天框）", () => {
  it.each(VIEWPORTS)("$name：在顶部，左缘在目标切换按钮右边，宽高足够", ({ w, h }) => {
    const box = debugPanelBox(w, h);
    const cycle = placeRects(HUD_LAYOUT, w, h).find((r) => r.id === "target")!;
    expect(box.top).toBeLessThanOrEqual(16);
    expect(box.left).toBeGreaterThanOrEqual(cycle.right);
    expect(box.right).toBeGreaterThan(box.left + 100);
    expect(box.bottom - box.top).toBeGreaterThanOrEqual(60);
  });

  it.each(VIEWPORTS)("$name：不压任何 HUD 格子（含短暂出现的）", ({ w, h }) => {
    const box = debugPanelBox(w, h);
    // 首领条（P2-C15）例外：只在选中首领时出现在顶部居中，调试面板是开发构建的开关面板（Ctrl+`），打首领时关掉即可。
    for (const r of placeRects(HUD_LAYOUT, w, h).filter((p) => p.id !== "boss-bar")) {
      expect(overlaps(box, r), `与 ${r.id} 重叠`).toBe(false);
    }
  });

  it.each(VIEWPORTS)("$name：整块在画面之内", ({ w, h }) => {
    const box = debugPanelBox(w, h);
    expect(box.left).toBeGreaterThanOrEqual(0);
    expect(box.top).toBeGreaterThanOrEqual(0);
    expect(box.right).toBeLessThanOrEqual(w);
    expect(box.bottom).toBeLessThanOrEqual(h);
  });
});

describe("调试面板样式与布局口径一致", () => {
  const css = readFileSync(fileURLToPath(new URL("./world.css", import.meta.url)), "utf8");
  const rule = /\.world__debug\s*\{([^}]*)\}/u.exec(css)?.[1] ?? "";

  it("贴顶部，左缘与宽度取布局变量", () => {
    expect(rule).toMatch(/top:\s*var\(--safe-min\)/u);
    expect(rule).toMatch(/left:[^;]*var\(--dbg-left\)/u);
    expect(rule).toMatch(/max-height:/u);
  });

  it("变量由布局模块给出", () => {
    expect(Object.keys(debugPanelVars())).toEqual(expect.arrayContaining(["--dbg-left", "--dbg-max-width", "--dbg-max-height"]));
  });
});
