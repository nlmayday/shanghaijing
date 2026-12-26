// @vitest-environment jsdom
// HUD 布局编辑模式（UI-SET-002）：五块各有外框可拖动、可缩放；不合法的位置不采用并标红；预设、恢复默认、保存、取消；标“同步未开放”。
import { cleanup, fireEvent, render, screen, within } from "@testing-library/react";
import { afterEach, beforeAll, describe, expect, it, vi } from "vitest";
import { th } from "../../../i18n/hud";
import { HudLayoutEditor } from "./HudLayoutEditor";
import { HUD_PRESETS } from "./layout-check";
import type { HudLayoutEdits } from "./layout-edit";

afterEach(cleanup);

// jsdom 没有 PointerEvent，fireEvent 退回普通 Event 会丢掉坐标；用带 pointerId 的 MouseEvent 补上（同 chat-resize.test）。
beforeAll(() => {
  if (typeof window.PointerEvent === "function") return;
  class TestPointerEvent extends MouseEvent {
    readonly pointerId: number;
    constructor(type: string, init: PointerEventInit = {}) {
      super(type, init);
      this.pointerId = init.pointerId ?? 0;
    }
  }
  Object.defineProperty(window, "PointerEvent", { value: TestPointerEvent, configurable: true });
});

const BLOCK_KEYS = {
  "quest-tracker": "loc.ui.hud.layout.block.quest_tracker",
  chat: "loc.ui.hud.layout.block.chat",
  minimap: "loc.ui.hud.layout.block.minimap",
  hotbar: "loc.ui.hud.layout.block.hotbar",
  target: "loc.ui.hud.layout.block.target",
} as const;
const PRESET_KEYS = { default: "loc.ui.hud.layout.preset.default", compact: "loc.ui.hud.layout.preset.compact", wide: "loc.ui.hud.layout.preset.wide" } as const;

function mount(edits: HudLayoutEdits = {}) {
  const onPreview = vi.fn<(e: HudLayoutEdits) => void>();
  const onSave = vi.fn<(e: HudLayoutEdits) => void>();
  const onCancel = vi.fn();
  render(<HudLayoutEditor edits={edits} viewW={1920} viewH={1080} onPreview={onPreview} onSave={onSave} onCancel={onCancel} />);
  const last = (): HudLayoutEdits => onPreview.mock.calls.at(-1)?.[0] ?? edits;
  return { onPreview, onSave, onCancel, last };
}

const block = (id: string): HTMLElement => screen.getByTestId(`hud-edit-${id}`);
const drag = (el: HTMLElement, dx: number, dy: number): void => {
  fireEvent.pointerDown(el, { pointerId: 1, button: 0, clientX: 500, clientY: 500 });
  fireEvent.pointerMove(el, { pointerId: 1, clientX: 500 + dx, clientY: 500 + dy });
  fireEvent.pointerUp(el, { pointerId: 1, clientX: 500 + dx, clientY: 500 + dy });
};

describe("HUD 布局编辑", () => {
  it("五块都有外框和名字；工具条有三个预设、恢复默认、保存、取消，并写明同步未开放", () => {
    mount();
    for (const [id, key] of Object.entries(BLOCK_KEYS)) expect(block(id).textContent).toContain(th(key));
    const bar = screen.getByTestId("hud-edit-toolbar");
    for (const key of Object.values(PRESET_KEYS)) expect(within(bar).getByRole("button", { name: th(key) })).toBeTruthy();
    for (const k of ["reset", "save", "cancel"] as const) expect(within(bar).getByRole("button", { name: th(`loc.ui.hud.layout.${k}`) })).toBeTruthy();
    expect(bar.textContent).toContain(th("loc.ui.hud.layout.sync_off"));
  });

  it("拖动小地图：按位移（吸附网格后）预览", () => {
    const s = mount();
    drag(block("minimap"), -40, 16);
    expect(s.last().minimap).toEqual({ dx: -40, dy: 16, scale: 1 });
  });

  it("拖进中央区域：标红、不采用，保留上一个合法位置", () => {
    const s = mount();
    const el = block("minimap");
    fireEvent.pointerDown(el, { pointerId: 1, button: 0, clientX: 500, clientY: 500 });
    fireEvent.pointerMove(el, { pointerId: 1, clientX: 460, clientY: 500 });
    fireEvent.pointerMove(el, { pointerId: 1, clientX: -100, clientY: 800 });
    expect(block("minimap").dataset["invalid"]).toBe("true");
    expect(s.last().minimap).toEqual({ dx: -40, dy: 0, scale: 1 });
    fireEvent.pointerUp(el, { pointerId: 1, clientX: -100, clientY: 800 });
    expect(block("minimap").dataset["invalid"]).toBeUndefined();
  });

  it("放大、缩小按钮按一档改缩放；聊天框没有缩放按钮", () => {
    const s = mount();
    fireEvent.click(within(block("target")).getByRole("button", { name: th("loc.ui.hud.layout.scale_up") }));
    expect(s.last().target?.scale).toBeCloseTo(1.05);
    fireEvent.click(within(block("target")).getByRole("button", { name: th("loc.ui.hud.layout.scale_down") }));
    expect(s.last().target?.scale).toBeCloseTo(1);
    expect(within(block("chat")).queryByRole("button", { name: th("loc.ui.hud.layout.scale_up") })).toBeNull();
  });

  it("放大会造成不合法时放大按钮不可用", () => {
    mount({ "quest-tracker": { dx: 0, dy: 240, scale: 1 } });
    const up = within(block("quest-tracker")).getByRole("button", { name: th("loc.ui.hud.layout.scale_up") });
    expect(up.getAttribute("aria-disabled")).toBe("true");
  });

  it("预设与恢复默认", () => {
    const s = mount();
    fireEvent.click(screen.getByRole("button", { name: th("loc.ui.hud.layout.preset.compact") }));
    expect(s.last()).toEqual(HUD_PRESETS.find((p) => p.id === "compact")?.edits);
    fireEvent.click(screen.getByRole("button", { name: th("loc.ui.hud.layout.reset") }));
    expect(s.last()).toEqual({});
  });

  it("保存交出当前布局；取消不交", () => {
    const s = mount();
    drag(block("target"), 16, 8);
    fireEvent.click(screen.getByRole("button", { name: th("loc.ui.hud.layout.save") }));
    expect(s.onSave).toHaveBeenCalledWith({ target: { dx: 16, dy: 8, scale: 1 } });
    fireEvent.click(screen.getByRole("button", { name: th("loc.ui.hud.layout.cancel") }));
    expect(s.onCancel).toHaveBeenCalledTimes(1);
  });
});
