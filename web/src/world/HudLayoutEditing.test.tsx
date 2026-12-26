// @vitest-environment jsdom
// 游戏页的 HUD 布局编辑层（UI-SET-002）：不在编辑时什么也不画；进入编辑后盖上编辑层，保存写本机并退出，取消恢复已保存的布局。
import { act, cleanup, fireEvent, render, screen } from "@testing-library/react";
import { afterEach, describe, expect, it } from "vitest";
import { th } from "../i18n/hud";
import HudLayoutEditing from "./HudLayoutEditing";
import { createHudLayoutStore } from "./hud-layout-store";

afterEach(cleanup);

const memory = (): Storage => {
  const m = new Map<string, string>();
  return { getItem: (k) => m.get(k) ?? null, setItem: (k, v) => void m.set(k, v), removeItem: (k) => void m.delete(k), clear: () => m.clear(), key: () => null, length: 0 };
};

describe("HUD 布局编辑层", () => {
  it("编辑中才显示；按预设预览，保存写本机并退出", () => {
    const storage = memory();
    const store = createHudLayoutStore(storage);
    render(<HudLayoutEditing store={store} />);
    expect(screen.queryByTestId("hud-edit")).toBeNull();
    act(() => store.startEdit());
    expect(screen.getByTestId("hud-edit")).toBeTruthy();
    fireEvent.click(screen.getByRole("button", { name: th("loc.ui.hud.layout.preset.compact") }));
    expect(store.get().shown).not.toEqual({});
    fireEvent.click(screen.getByRole("button", { name: th("loc.ui.hud.layout.save") }));
    expect(screen.queryByTestId("hud-edit")).toBeNull();
    expect(storage.getItem("shj.hud-layout.v1")).not.toBeNull();
  });

  it("取消：回到已保存的布局", () => {
    const store = createHudLayoutStore(memory());
    render(<HudLayoutEditing store={store} />);
    act(() => store.startEdit());
    fireEvent.click(screen.getByRole("button", { name: th("loc.ui.hud.layout.preset.compact") }));
    fireEvent.click(screen.getByRole("button", { name: th("loc.ui.hud.layout.cancel") }));
    expect(store.get()).toEqual({ shown: {}, saved: {}, editing: false });
    expect(screen.queryByTestId("hud-edit")).toBeNull();
  });
});
