// 通用控件的交互状态都要在样式里画出来（P1 界面打磨：正常、悬停、按下、聚焦、禁用一眼可辨）。
// jsdom 不算样式，这里直接查样式表里有没有对应的选择器。
import { readFileSync } from "node:fs";
import { fileURLToPath } from "node:url";
import { describe, expect, it } from "vitest";

const read = (rel: string): string =>
  readFileSync(fileURLToPath(new URL(`../src/${rel}`, import.meta.url)), "utf8").replace(/\/\*[\s\S]*?\*\//gu, "");

interface ControlRules {
  readonly file: string;
  readonly selectors: readonly string[];
}

const CONTROLS: Readonly<Record<string, ControlRules>> = {
  button: {
    file: "ui/button.css",
    selectors: [
      ".ui-button:hover",
      ".ui-button:active",
      ".ui-button:focus-visible",
      '.ui-button[data-state="disabled"]',
      '.ui-button[data-state="pending"]',
      ".ui-button--primary:hover",
      ".ui-button--primary:active",
      ".ui-button--secondary",
    ],
  },
  textfield: {
    file: "ui/text-field.css",
    selectors: [".ui-textfield__input:hover", ".ui-textfield__input:focus-visible", '[data-view="disabled"]', '[data-view="error"]'],
  },
  tabs: { file: "ui/tabs.css", selectors: [".ui-tab:hover", ".ui-tab:active", ".ui-tab:focus-visible", '.ui-tab[aria-selected="true"]', '.ui-tab[aria-disabled="true"]'] },
  panel: { file: "ui/panel.css", selectors: [".ui-panel::before", ".ui-panel::after"] },
  // HUD 皮肤（P1 界面打磨）：框体有角饰，按钮与技能键有悬停、按下、聚焦、禁用，未解锁有锁形。
  hud: {
    file: "app/panels/hud/hud-skin.css",
    selectors: [
      ".hud-self::before",
      ".hud-target::before",
      ".hud-button:hover",
      ".hud-button:active",
      '.hud-button[aria-disabled="true"]',
      ".hud-skill:hover",
      ".hud-skill:active",
      '.hud-skill[data-state="ready"]',
      '.hud-skill[data-state="cooldown"]',
      '.hud-skill[data-state="locked"]',
      ".hud-skill--empty",
      ".hud-skill__lock",
      ".hud-skill__lock::before",
      '.hud-skill[data-slot="basic"]',
    ],
  },
  // 选角与建角皮肤：卡片悬停与选中、门派色调、头像裁切、未开放门派压暗。
  roster: {
    file: "app/panels/roster/roster-skin.css",
    selectors: [
      ".role-card:hover",
      ".role-card__portrait",
      ".role-card__emblem",
      ".role-slot--empty:hover",
      '[data-sect="qingming"]',
      '[data-sect="zhenyue"]',
      '[data-sect="baicao"]',
      '[data-sect="wanling"]',
      ".class-card__radio:hover",
      '.class-card__radio[aria-checked="true"]',
      '.class-card__radio[aria-disabled="true"]',
      ".create-showcase__art",
    ],
  },
};

describe("通用控件的状态样式", () => {
  for (const [name, rule] of Object.entries(CONTROLS)) {
    it(`${name}：${rule.selectors.length} 种状态都有样式`, () => {
      const css = read(rule.file);
      for (const sel of rule.selectors) expect(css.includes(sel), `${rule.file} 缺 ${sel}`).toBe(true);
    });
  }

  it("按钮与面板用材质 tokens（渐变底），不是纯色块", () => {
    expect(read("ui/button.css")).toContain("var(--grad-gold)");
    expect(read("ui/button.css")).toContain("var(--grad-secondary)");
    expect(read("ui/panel.css")).toContain("var(--grad-panel)");
    expect(read("ui/panel.css")).toContain("var(--pattern-cloud)");
    expect(read("app/panels/hud/hud-skin.css")).toContain("var(--grad-hp)");
    expect(read("app/panels/hud/hud-skin.css")).toContain("var(--grad-mp)");
  });
});
