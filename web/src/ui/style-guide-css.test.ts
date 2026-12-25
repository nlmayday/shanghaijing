import { readFileSync } from "node:fs";
import { fileURLToPath } from "node:url";
import { describe, expect, it } from "vitest";

// 方案 C 样式参考单（总指挥 2026-12-02）：通用控件只引用 tokens，形状与四态按参考单。jsdom 不算样式，这里锁住样式规则。
const read = (f: string): string => readFileSync(fileURLToPath(new URL(f, import.meta.url)), "utf8");

/** 选择器的声明块（第一个精确匹配的规则）。 */
function rule(css: string, selector: string): string {
  const escaped = selector.replace(/[.*+?^${}()|[\]\\]/gu, "\\$&");
  return new RegExp(`(?:^|\\n|,\\s*)${escaped}\\s*(?:,[^{]*)?\\{([^}]*)\\}`, "u").exec(css)?.[1] ?? "";
}

describe("按钮四态（主、次、大号进入）", () => {
  const css = read("./button.css");

  it("主按钮青绿底、圆角 18；悬停亮度 +12% 加青玉外辉；按下下沉 1 单位、亮度 −10%", () => {
    expect(rule(css, ".ui-button--primary")).toMatch(/background:\s*var\(--grad-btn-primary\)/u);
    expect(rule(css, ".ui-button")).toMatch(/border-radius:\s*var\(--r-btn\)/u);
    expect(rule(css, ".ui-button--primary:hover")).toMatch(/filter:\s*brightness\(1\.12\)/u);
    expect(rule(css, ".ui-button--primary:hover")).toMatch(/var\(--sh-glow-jade\)/u);
    expect(rule(css, ".ui-button--primary:active")).toMatch(/filter:\s*brightness\(0\.9\)/u);
    expect(rule(css, ".ui-button:active")).toMatch(/translateY\(var\(--border-hairline\)\)/u);
  });

  it("禁用统一：饱和度 −70%、透明度 55%（主按钮、次按钮、大号按钮同一规格）", () => {
    const disabled = rule(css, '.ui-button[data-state="disabled"]');
    expect(disabled).toMatch(/filter:\s*saturate\(0\.3\)/u);
    expect(disabled).toMatch(/opacity:\s*0\.55/u);
    expect(css).not.toMatch(/\.ui-button--primary\[data-state="disabled"\]/u);
  });

  it("待填写态（awaiting）保持外形、只降亮度：不去饱和、不半透明（总指挥 2026-12-02 裁决）", () => {
    const r = rule(css, '.ui-button[data-state="disabled"][data-awaiting="true"]');
    expect(r).toMatch(/filter:\s*brightness\(0\.\d+\)/u);
    expect(r).toMatch(/opacity:\s*1/u);
    expect(r).not.toMatch(/saturate/u);
  });

  it("次按钮 #1F2D2B 底、#9E7A43 描边", () => {
    const sec = rule(css, ".ui-button--secondary");
    expect(sec).toMatch(/background:\s*var\(--c-btn-secondary\)/u);
    expect(sec).toMatch(/border-color:\s*var\(--c-btn-secondary-line\)/u);
  });

  it("大号进入按钮：高 56、圆角 22、渐变底、2 单位金边", () => {
    const hero = rule(css, ".ui-button--hero");
    expect(hero).toMatch(/min-height:\s*calc\(56 \* var\(--u\)\)/u);
    expect(hero).toMatch(/border-radius:\s*var\(--r-hero\)/u);
    expect(hero).toMatch(/background:\s*var\(--grad-btn-hero\)/u);
    expect(hero).toMatch(/border-width:\s*var\(--border-thick\)/u);
  });
});

describe("面板、输入框、页签、提示框、进度条", () => {
  it("面板：渐变底、2 单位金边、圆角 12、参考单阴影", () => {
    const r = rule(read("./panel.css"), ".ui-panel");
    expect(r).toMatch(/var\(--grad-panel\)/u);
    expect(r).toMatch(/border:\s*var\(--border-thick\) solid var\(--c-gold\)/u);
    expect(r).toMatch(/border-radius:\s*var\(--r-panel\)/u);
    expect(r).toMatch(/var\(--sh-panel\)/u);
  });

  it("输入框：参考单底色、1 单位金边、圆角 10，focus 青玉辉光", () => {
    const css = read("./text-field.css");
    const r = rule(css, ".ui-textfield__input");
    expect(r).toMatch(/background:\s*var\(--c-input\)/u);
    expect(r).toMatch(/border:\s*var\(--border-hairline\) solid var\(--c-gold\)/u);
    expect(r).toMatch(/border-radius:\s*var\(--r-input\)/u);
    expect(rule(css, ".ui-textfield__input:focus-visible")).toMatch(/var\(--sh-focus-jade\)/u);
  });

  it("页签：选中青绿渐变加金线，未选深玉底加 60% 金线，下边 2 单位指示线", () => {
    const css = read("./tabs.css");
    expect(rule(css, ".ui-tab")).toMatch(/background:\s*var\(--c-tab\)/u);
    expect(rule(css, ".ui-tab")).toMatch(/var\(--c-gold-60\)/u);
    expect(rule(css, '.ui-tab[aria-selected="true"]')).toMatch(/background:\s*var\(--grad-tab-active\)/u);
    expect(rule(css, ".ui-tab::after")).toMatch(/height:\s*var\(--border-thick\)/u);
  });

  it("提示框：参考单底色、1 单位金边、圆角 8、参考单阴影", () => {
    const r = rule(read("./tooltip.css"), ".ui-tip");
    expect(r).toMatch(/background:\s*var\(--c-tip\)/u);
    expect(r).toMatch(/border:\s*var\(--border-hairline\) solid var\(--c-gold\)/u);
    expect(r).toMatch(/border-radius:\s*var\(--r-tip\)/u);
    expect(r).toMatch(/var\(--sh-tip\)/u);
  });

  it("进度条：槽底与 1 单位金边", () => {
    const r = rule(read("./progress.css"), ".ui-progress__track");
    expect(r).toMatch(/background:\s*var\(--c-bar-track\)/u);
    expect(r).toMatch(/border:\s*var\(--border-hairline\) solid var\(--c-gold\)/u);
  });
});

describe("面板禁用状态的原因文字（总指挥 2026-12-08：对比度至少 4.5:1）", () => {
  it("原因用正文次级色（tokens 里对背景与面板不低于 4.5:1），不用禁用色；面板不整体降透明度（会把文字拉到 4.5 以下）", () => {
    expect(rule(read("./state-view.css"), ".ui-state--disabled")).toMatch(/color:\s*var\(--c-text-dim\)/u);
    expect(rule(read("./panel.css"), '.ui-panel[data-state="disabled"]')).not.toMatch(/opacity/u);
  });
});

// 窗口通用规范（WINDOW_SPEC.md 第 10–17 节，总指挥 2026-12-25 批准）：四类容器一套材质。
describe("窗口与对话框同一套材质", () => {
  const panel = read("./panel.css");
  const dialog = read("./dialog.css");
  const menu = read("../app/panels/system-menu/system-menu.css");
  const win = read("./window.css");

  it("对话框与系统菜单用窗口材质：云纹加面板渐变、2 单位金边、面板圆角，不用平面色块", () => {
    for (const r of [rule(dialog, ".ui-dialog"), rule(menu, ".system-menu")]) {
      expect(r).toMatch(/background:\s*var\(--pattern-cloud\),\s*var\(--grad-panel\)/u);
      expect(r).toMatch(/border:\s*var\(--border-thick\) solid var\(--c-gold\)/u);
      expect(r).toMatch(/border-radius:\s*var\(--r-panel\)/u);
      expect(r).not.toMatch(/--c-surface|--r-lg/u);
    }
  });

  it("窗口金边内侧一圈青玉细线；非焦点窗口边框降为 --c-win-border-idle，焦点窗口加辉光", () => {
    expect(rule(panel, ".ui-panel")).toMatch(/inset 0 0 0 var\(--border-hairline\) var\(--c-panel-inner\)/u);
    expect(rule(win, ".ui-window .ui-panel")).toMatch(/border-color:\s*var\(--c-win-border-idle\)/u);
    const focused = rule(win, '.ui-window[data-focused] .ui-panel');
    expect(focused).toMatch(/border-color:\s*var\(--c-gold\)/u);
    // 亮色地面上也要分得清（总指挥 2026-12-25 验收意见）：金线外圈加一圈暗边再加金辉。
    expect(focused).toMatch(/var\(--sh-win-focus\)/u);
  });

  it("标题栏高 --win-title-h；开窗从 --win-open-scale 缩放淡入，时长 --dur-base", () => {
    expect(rule(panel, ".ui-panel__header")).toMatch(/min-height:\s*var\(--win-title-h\)/u);
    expect(rule(win, ".ui-window")).toMatch(/animation:\s*ui-window-open var\(--dur-base\) var\(--ease-out\)/u);
    expect(win).toMatch(/@keyframes ui-window-open\s*\{\s*from\s*\{[^}]*scale\(var\(--win-open-scale\)\)/u);
  });
});
