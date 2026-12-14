// 系统窗口的样式约定（P2 骨架验收意见）：jsdom 不算样式，这里直接查样式表里有没有对应规则。
import { readFileSync } from "node:fs";
import { fileURLToPath } from "node:url";
import { describe, expect, it } from "vitest";

const css = (rel: string): string => readFileSync(fileURLToPath(new URL(rel, import.meta.url)), "utf8").replace(/\/\*[\s\S]*?\*\//gu, "");

/** 取一条选择器的规则体（第一处）。 */
function rule(text: string, selector: string): string {
  const at = text.indexOf(`${selector} {`);
  if (at < 0) return "";
  return text.slice(at, text.indexOf("}", at));
}

describe("系统窗口样式", () => {
  it("背包格子区在窗口里占满剩余高度、超出可滚动，滚动条看得见（满 70 格时第 41 格以后也能看到）", () => {
    const text = css("./bag/bag.css");
    const grid = rule(text, ".bag__grid");
    expect(grid).toMatch(/overflow-y:\s*auto/u);
    expect(grid).toMatch(/flex:\s*1/u);
    expect(grid).toMatch(/scrollbar-gutter:\s*stable/u);
    // 常显滚动条：WebKit 系画出滑块；其他浏览器用标准属性。
    expect(rule(text, ".bag__grid::-webkit-scrollbar-thumb")).toMatch(/background:/u);
    expect(text).toMatch(/scrollbar-color:/u);
  });

  it("定高窗口：正文区按窗口高度伸缩，内容超出在里面滚动，窗口不越过默认落点的高度", () => {
    const win = css("../../ui/window.css");
    expect(rule(win, ".ui-window[data-fixed-height]")).toMatch(/height:/u);
    expect(rule(win, ".ui-window[data-fixed-height] .ui-panel__body")).toMatch(/min-height:\s*0/u);
  });

  it("仓库与背包两块格子区：外盒占满剩余高度、格子区贴底（整行高度由 grid-fit 定），超出可滚动", () => {
    const box = rule(css("./warehouse/warehouse.css"), ".wh__grid-box");
    expect(box).toMatch(/flex:\s*1/u);
    expect(box).toMatch(/justify-content:\s*flex-end/u);
    const grid = rule(css("./warehouse/warehouse.css"), ".wh__grid");
    expect(grid).toMatch(/overflow-y:\s*auto/u);
    expect(grid).toMatch(/max-height:\s*100%/u);
    expect(grid).toMatch(/scrollbar-gutter:\s*stable/u);
  });

  it("角色窗口的装备详情栏有最小宽度，“选择一件装备查看详情”不折行", () => {
    expect(rule(css("./character/character.css"), ".char__col--detail")).toMatch(/min-width:/u);
  });
});
