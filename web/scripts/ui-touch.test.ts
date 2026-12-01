import { readdirSync, readFileSync } from "node:fs";
import { fileURLToPath } from "node:url";
import { describe, expect, it } from "vitest";
import { basePx, parseBaseTokens } from "./tokens-lib.ts";

// 844×390 下每个可点击控件的最小可点击区域不小于触控目标 token（jsdom 不做布局，这里检查样式规则；
// 真实尺寸由 e2e 冒烟脚本在浏览器里量）。
const uiDir = new URL("../src/ui/", import.meta.url);
const tokens = parseBaseTokens(readFileSync(fileURLToPath(new URL("../src/styles/tokens.css", import.meta.url)), "utf8"));
const css = readdirSync(uiDir)
  .filter((f) => f.endsWith(".css"))
  .map((f) => readFileSync(fileURLToPath(new URL(f, uiDir)), "utf8"))
  .join("\n");

// 所有可点击元素的类名。新增可点击元素要登记在这里。
const INTERACTIVE = [
  ".ui-button",
  ".ui-slot",
  ".ui-tab",
  ".ui-panel__close",
  ".ui-dialog__check",
  ".ui-dialog__input",
  ".ui-textfield__input",
  ".ui-toast__action",
  ".ui-state__retry",
  ".ui-conn__retry",
  ".ui-dialogue__option",
];

function ruleBody(selector: string): string {
  const esc = selector.replace(/[.*+?^${}()|[\]\\]/gu, "\\$&");
  const m = new RegExp(`(^|\\})\\s*${esc}\\s*\\{([^}]*)\\}`, "u").exec(css);
  if (!m?.[2]) throw new Error(`样式里找不到 ${selector} 的规则`);
  return m[2];
}

function sizeToken(body: string, prop: "min-width" | "min-height"): number {
  const m = new RegExp(`${prop}\\s*:\\s*var\\((--[\\w-]+)\\)`, "u").exec(body);
  if (!m?.[1]) return 0;
  return basePx(tokens, m[1]);
}

describe("可点击区域", () => {
  const touchMin = basePx(tokens, "--touch-min");
  it.each(INTERACTIVE)("%s 的最小宽高不小于 --touch-min", (selector) => {
    const body = ruleBody(selector);
    expect(sizeToken(body, "min-height"), `${selector} min-height`).toBeGreaterThanOrEqual(touchMin);
    if (selector !== ".ui-dialog__input") {
      expect(sizeToken(body, "min-width"), `${selector} min-width`).toBeGreaterThanOrEqual(touchMin);
    }
  });

  it("战斗尺寸按钮不小于 --touch-combat", () => {
    const body = ruleBody(".ui-button--combat");
    expect(sizeToken(body, "min-height")).toBeGreaterThanOrEqual(basePx(tokens, "--touch-combat"));
    expect(sizeToken(body, "min-width")).toBeGreaterThanOrEqual(basePx(tokens, "--touch-combat"));
  });
});
