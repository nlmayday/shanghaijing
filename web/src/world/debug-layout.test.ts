import { readFileSync } from "node:fs";
import { fileURLToPath } from "node:url";
import { describe, expect, it } from "vitest";
import { HUD_LAYOUT, placeRects } from "../app/panels/hud/hud-layout";
import protoConfig from "./data/proto-config.json";
import { debugPanelBox, debugPanelVars } from "./debug-layout";

const VIEWPORTS = [
  { name: "844×390", w: 844, h: 390 },
  { name: "1280×720", w: 1280, h: 720 },
] as const;

const overlaps = (
  a: { left: number; top: number; right: number; bottom: number },
  b: { left: number; top: number; right: number; bottom: number },
): boolean => a.left < b.right && b.left < a.right && a.top < b.bottom && b.top < a.bottom;

describe("调试面板布局（与左下角摇杆区、HUD 互不重叠）", () => {
  it.each(VIEWPORTS)("$name：整块在摇杆区（左侧 zoneWidthRatio）之外", ({ w, h }) => {
    const box = debugPanelBox(w, h);
    expect(box.left).toBeGreaterThanOrEqual(w * protoConfig.joystick.zoneWidthRatio);
    expect(box.right).toBeGreaterThan(box.left);
  });

  it.each(VIEWPORTS)("$name：不压任何 HUD 格子（含短暂出现的）", ({ w, h }) => {
    const box = debugPanelBox(w, h);
    for (const r of placeRects(HUD_LAYOUT, w, h)) {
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

  it("位置只用布局算出的变量，不再贴左下角", () => {
    expect(rule).toMatch(/left:\s*calc\(var\(--dbg-left-ratio\)/u);
    expect(rule).toMatch(/max-width:/u);
    expect(rule).toMatch(/max-height:/u);
    expect(rule).not.toMatch(/left:\s*var\(--safe-min\)/u);
  });

  it("变量由布局模块给出", () => {
    expect(Object.keys(debugPanelVars())).toEqual(
      expect.arrayContaining(["--dbg-left-ratio", "--dbg-right-reserve", "--dbg-max-height"]),
    );
  });
});
