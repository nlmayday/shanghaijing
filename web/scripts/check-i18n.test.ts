import { describe, expect, it } from "vitest";
import { checkCopyUsage, KEY_PATTERN } from "./check-i18n.ts";

const table = {
  "loc.ui.home.title": "a",
  "loc.ui.home.unused": "b",
  "loc.ui.quality.fan": "c",
  "loc.ui.quality.ling": "d",
};

describe("文案表与代码对照", () => {
  it("文案表有键但代码没用到：报出", () => {
    const r = checkCopyUsage(table, [
      { file: "src/a.tsx", text: 't("loc.ui.home.title"); lookup(`loc.ui.quality.${id}`)' },
    ]);
    expect(r.unused).toEqual(["loc.ui.home.unused"]);
    expect(r.missing).toEqual([]);
  });

  it("配置内容文案（loc.skill 等）由配置引用，代码里没有字面键也不报没用到", () => {
    const r = checkCopyUsage({ ...table, "loc.skill.qmj_a1.name": "破军斩", "loc.class.qmj.name": "青冥剑宗" }, [
      { file: "src/a.tsx", text: '"loc.ui.home.title" "loc.ui.home.unused" `loc.ui.quality.${id}`' },
    ]);
    expect(r.unused).toEqual([]);
  });

  it("物品模板名 loc.item.<模板>.name 由配置下发，不报没用到；其他 loc.item 界面键照常报", () => {
    const r = checkCopyUsage({ ...table, "loc.item.mat_ref_lq.name": "青石砂", "loc.item.slot.weapon": "武器" }, [
      { file: "src/a.tsx", text: '"loc.ui.home.title" "loc.ui.home.unused" `loc.ui.quality.${id}`' },
    ]);
    expect(r.unused).toEqual(["loc.item.slot.weapon"]);
  });

  it("代码用了但文案表没有：报出并指出文件", () => {
    const r = checkCopyUsage(table, [
      { file: "src/a.tsx", text: 't("loc.ui.home.title"); t("loc.ui.home.subtitle"); `loc.ui.quality.${q}` "loc.ui.home.unused"' },
    ]);
    expect(r.unused).toEqual([]);
    expect(r.missing).toEqual([{ key: "loc.ui.home.subtitle", file: "src/a.tsx" }]);
  });

  it("模板前缀拼出的键视为已用，但前缀下一个键都没有时报缺失", () => {
    const r = checkCopyUsage(table, [
      { file: "src/b.ts", text: '"loc.ui.home.title" "loc.ui.home.unused" `loc.ui.quality.${x}` `loc.ui.risk.${y}`' },
    ]);
    expect(r.unused).toEqual([]);
    expect(r.missing).toEqual([{ key: "loc.ui.risk.*", file: "src/b.ts" }]);
  });

  it("键名格式：loc.<域>.<对象>.<字段>，小写下划线", () => {
    expect(KEY_PATTERN.test("loc.ui.home.title")).toBe(true);
    expect(KEY_PATTERN.test("loc.err.invalid_argument")).toBe(true);
    expect(KEY_PATTERN.test("app.title")).toBe(false);
    expect(KEY_PATTERN.test("loc.UI.home")).toBe(false);
    expect(KEY_PATTERN.test("loc.ui")).toBe(false);
  });
});
