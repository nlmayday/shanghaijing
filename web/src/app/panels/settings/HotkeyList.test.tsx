// @vitest-environment jsdom
import { act, cleanup, fireEvent, render, screen, within } from "@testing-library/react";
import { afterEach, describe, expect, it } from "vitest";
import { tset } from "../../../i18n/settings";
import { DEFAULT_BINDINGS } from "../../keymap/keymap";
import { createKeymapStore } from "../../keymap/keymap-store";
import { HotkeyList } from "./HotkeyList";

afterEach(cleanup);

const row = (id: string): HTMLElement => document.querySelector(`[data-action='${id}']`) as HTMLElement;
const keyButton = (id: string): HTMLButtonElement => within(row(id)).getByRole("button") as HTMLButtonElement;
const press = (code: string): void => {
  act(() => {
    window.dispatchEvent(new KeyboardEvent("keydown", { code, bubbles: true, cancelable: true }));
  });
};

describe("快捷键列表：改键（UI-SET-002，本机存，同步未开放）", () => {
  it("不给键位存储时照旧只读：没有改键按钮，写着改键后续开放", () => {
    render(<HotkeyList />);
    expect(within(row("attack")).queryByRole("button")).toBeNull();
    expect(screen.getByTestId("settings-rebind-unopened")).not.toBeNull();
  });

  it("给了键位存储：可改的动作有键位按钮，标“同步未开放”；移动与取消目标是固定的", () => {
    render(<HotkeyList keymap={createKeymapStore(null)} />);
    expect(keyButton("attack").textContent).toBe("Space / J");
    expect(screen.getByTestId("settings-keys-sync")).not.toBeNull();
    expect(screen.queryByTestId("settings-rebind-unopened")).toBeNull();
    for (const id of ["move", "cancel_target"]) {
      expect(within(row(id)).queryByRole("button"), id).toBeNull();
      expect(row(id).textContent).toContain(tset("loc.ui.settings.hotkeys.fixed"));
    }
  });

  it("点键位按钮进入等按键；按 F 后普攻改成 F，存进键位存储", () => {
    const keymap = createKeymapStore(null);
    render(<HotkeyList keymap={keymap} />);
    fireEvent.click(keyButton("attack"));
    expect(keyButton("attack").getAttribute("aria-pressed")).toBe("true");
    expect(keyButton("attack").textContent).toBe(tset("loc.ui.settings.hotkeys.press_key"));
    press("KeyF");
    expect(keymap.get().attack).toEqual(["KeyF"]);
    expect(keyButton("attack").textContent).toBe("F");
    expect(keyButton("attack").getAttribute("aria-pressed")).toBe("false");
  });

  it("改到别的动作在用的键：两者交换，并说明和谁交换了", () => {
    const keymap = createKeymapStore(null);
    render(<HotkeyList keymap={keymap} />);
    fireEvent.click(keyButton("skill_1"));
    press("Digit2");
    expect(keyButton("skill_1").textContent).toBe("2");
    expect(keyButton("skill_2").textContent).toBe("1");
    expect(screen.getByRole("status").textContent).toBe(tset("loc.ui.settings.hotkeys.swapped", { action: tset("loc.ui.settings.hotkeys.action.skill", { n: 2 }) }));
  });

  it("保留键被拒并说明；Esc 退出等按键、不改", () => {
    const keymap = createKeymapStore(null);
    render(<HotkeyList keymap={keymap} />);
    fireEvent.click(keyButton("attack"));
    press("KeyW");
    expect(screen.getByRole("status").textContent).toBe(tset("loc.ui.settings.hotkeys.reserved", { key: "W" }));
    expect(keyButton("attack").getAttribute("aria-pressed")).toBe("true");
    press("Escape");
    expect(keyButton("attack").getAttribute("aria-pressed")).toBe("false");
    expect(keymap.get()).toEqual(DEFAULT_BINDINGS);
  });

  it("恢复默认键位", () => {
    const keymap = createKeymapStore(null);
    keymap.rebind("map", "F2");
    render(<HotkeyList keymap={keymap} />);
    expect(keyButton("map").textContent).toBe("F2");
    fireEvent.click(screen.getByRole("button", { name: tset("loc.ui.settings.hotkeys.reset") }));
    expect(keymap.get()).toEqual(DEFAULT_BINDINGS);
    expect(keyButton("map").textContent).toBe("M");
  });
});
