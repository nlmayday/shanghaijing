import { readFileSync } from "node:fs";
import { fileURLToPath } from "node:url";
import { describe, expect, it } from "vitest";
import { HUD_LAYOUT, type HudAnchor } from "./hud-layout";

// 布局规格里用到的每种锚点，hud.css 都要有把格子放到对应边角的规则（与 placeRects 同口径）。
// P1-D12 部署实测：技能区五格都是 bottom-right，hud.css 没有这条规则，格子按 top 落到左上角被自身框盖住，右下角空着。
const css = readFileSync(fileURLToPath(new URL("./hud.css", import.meta.url)), "utf8");

function ruleOf(anchor: HudAnchor): string | null {
  const m = new RegExp(`\\.hud__slot\\[data-anchor="${anchor}"\\]\\s*\\{([^}]*)\\}`, "u").exec(css);
  return m === null ? null : (m[1] ?? "");
}

/** 规则里某个属性的值（去空白），没有为 null。 */
function propOf(rule: string, prop: string): string | null {
  const m = new RegExp(`(?:^|;|\\s)${prop}\\s*:\\s*([^;]+);`, "u").exec(rule);
  return m === null ? null : (m[1] ?? "").replace(/\s+/gu, "");
}

const anchors = [...new Set(HUD_LAYOUT.map((r) => r.anchor))];

describe("HUD 锚点样式", () => {
  it.each(anchors)("%s 有定位规则", (anchor) => {
    expect(ruleOf(anchor)).not.toBeNull();
  });

  it("bottom-right 按离右边 x、离下边 y 定位，并取消默认的 top", () => {
    const rule = ruleOf("bottom-right") ?? "";
    expect(propOf(rule, "right")).toBe("calc(var(--hx)*var(--u))");
    expect(propOf(rule, "bottom")).toBe("calc(var(--hy)*var(--u))");
    expect(propOf(rule, "top")).toBe("auto");
  });

  it("底座一组按 --hpk 右推（窄窗口让开聊天框），聊天框按中央区域下沿收高（与 placeRects 同口径）", () => {
    expect(css).toMatch(/\.hud__slot\[data-push="dock"\]\s*\{[^}]*left:\s*calc\(50%\s*\+\s*var\(--hx\)\s*\*\s*var\(--u\)\s*\+\s*max\(calc\(0\s*\*\s*var\(--u\)\),\s*var\(--hpk\)\s*\*\s*var\(--u\)\s*-\s*50%\)\)/u);
    expect(css).toMatch(/\.hud__slot\[data-cap="center"\]\s*\{[^}]*height:\s*min\(calc\(var\(--hh\)\s*\*\s*var\(--u\)\),\s*calc\(20%\s*-\s*var\(--hy\)\s*\*\s*var\(--u\)\)\)/u);
  });
});
