// @vitest-environment jsdom
import { describe, expect, it } from "vitest";
import panelKeys from "./panel-keys.json";
import { panelForKey, type PanelKeyEvent } from "./panel-hotkeys";
import { DEFAULT_BINDINGS } from "../keymap/keymap";

// P2-C10/C11 世界接线：系统窗口的快捷键读 panel-keys.json；焦点在输入框里时不生效。
const ev = (code: string, over: Partial<PanelKeyEvent> = {}): PanelKeyEvent => ({ code, repeat: false, ctrlKey: false, altKey: false, metaKey: false, target: document.body, ...over });

describe("系统窗口快捷键", () => {
  it("地图键（panel-keys.json）打开地图", () => {
    for (const code of panelKeys.map) expect(panelForKey(ev(code), ["map"])).toBe("map");
  });

  it("没接上的窗口（背包、角色）不响应", () => {
    expect(panelForKey(ev(panelKeys.bag[0] ?? ""), ["map"])).toBeNull();
    expect(panelForKey(ev(panelKeys.character[0] ?? ""), ["map"])).toBeNull();
  });

  it("焦点在输入框、文本框、下拉框或可编辑区域里不生效", () => {
    const input = document.createElement("input");
    const area = document.createElement("textarea");
    const select = document.createElement("select");
    const editable = document.createElement("div");
    editable.setAttribute("contenteditable", "true");
    for (const target of [input, area, select, editable]) expect(panelForKey(ev("KeyM", { target }), ["map"]), target.tagName).toBeNull();
  });

  it("按住不放的重复、带 Ctrl/Alt/Meta 的组合键不响应", () => {
    expect(panelForKey(ev("KeyM", { repeat: true }), ["map"])).toBeNull();
    expect(panelForKey(ev("KeyM", { ctrlKey: true }), ["map"])).toBeNull();
    expect(panelForKey(ev("KeyM", { altKey: true }), ["map"])).toBeNull();
    expect(panelForKey(ev("KeyM", { metaKey: true }), ["map"])).toBeNull();
  });

  it("其他键不响应", () => {
    expect(panelForKey(ev("KeyQ"), ["map"])).toBeNull();
  });

  it("改键（UI-SET-002）：传入当前键位时按它判断，原来的 M 不再开地图", () => {
    const bindings = { ...DEFAULT_BINDINGS, map: ["F2"] };
    expect(panelForKey(ev("F2"), ["map"], bindings)).toBe("map");
    expect(panelForKey(ev("KeyM"), ["map"], bindings)).toBeNull();
  });
});

