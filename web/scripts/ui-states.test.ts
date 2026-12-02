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
  // 选角与建角（登录重做）：色调、列表行（悬停、选中、禁用、空槽）、展示区、门派卡（悬停、选中、禁用）。
  rosterSkin: {
    file: "app/panels/roster/roster-skin.css",
    selectors: ['[data-sect="qingming"]', '[data-sect="zhenyue"]', '[data-sect="baicao"]', '[data-sect="wanling"]'],
  },
  rosterList: {
    file: "app/panels/roster/roster-list.css",
    selectors: [".role-row:hover", '.role-row[data-selected="true"]', '.role-row[data-disabled="true"]', ".role-row--empty:hover", ".role-row__main:focus-visible"],
  },
  create: {
    file: "app/panels/roster/create.css",
    selectors: [
      ".class-card__radio:hover",
      ".class-card__radio:active",
      ".class-card__radio:focus-visible",
      '.class-card__radio[aria-checked="true"]',
      '.class-card__radio[aria-disabled="true"]',
      ".create-showcase__art",
    ],
  },
  checkbox: {
    file: "ui/checkbox.css",
    selectors: [".ui-checkbox__box:hover", ".ui-checkbox__box:focus-visible", '.ui-checkbox__box[aria-checked="true"]', '.ui-checkbox__box[aria-invalid="true"]', '.ui-checkbox[data-disabled="true"]'],
  },
  heroButton: {
    file: "ui/button.css",
    // 方案 C 样式参考单：禁用统一为 .ui-button[data-state="disabled"]（饱和度 −70%、透明度 55%），主、次、大号同一规格。
    selectors: [".ui-button--hero", '.ui-button--hero[data-state="idle"]', '.ui-button[data-state="disabled"]', ".ui-button--primary:hover", ".ui-button--primary:active"],
  },
  serverPicker: {
    file: "app/account/login-panels.css",
    selectors: [".server-picker__row:hover", ".server-picker__row:focus-visible", '.server-picker__row[aria-disabled="true"]', '.server-option[aria-selected="true"]', ".notice-item__head:hover", ".notice-item__head:focus-visible"],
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
    expect(read("ui/button.css")).toContain("var(--grad-btn-primary)");
    expect(read("ui/button.css")).toContain("var(--grad-btn-hero)");
    expect(read("ui/panel.css")).toContain("var(--grad-panel)");
    expect(read("ui/panel.css")).toContain("var(--pattern-cloud)");
    expect(read("app/panels/hud/hud-skin.css")).toContain("var(--grad-hp)");
    expect(read("app/panels/hud/hud-skin.css")).toContain("var(--grad-mp)");
  });
});

describe("登录主视觉整幅可见（总指挥验收意见）", () => {
  it("暗化层是面板背后的局部径向暗晕，不再整块压暗左半边", () => {
    const css = read("app/account/keyart.css");
    const rule = /\.keyart__quiet\s*\{[^}]*\}/u.exec(css)?.[0] ?? "";
    expect(rule).toContain("radial-gradient");
    expect(rule).not.toContain("quiet-left");
  });
});

describe("建角门派列表高度随内容（总指挥验收意见）", () => {
  it("门派列表面板不拉伸到整列高度，按内容收高", () => {
    const css = read("app/panels/roster/create.css");
    const block = css.match(/\.create-classes\s*\{([^}]*)\}/u)?.[1] ?? "";
    expect(block).toMatch(/align-self:\s*flex-start/u);
  });
});
