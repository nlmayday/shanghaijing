// @vitest-environment jsdom
import { cleanup, fireEvent, render, screen, within } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import { tset } from "../../../i18n/settings";
import GameSettingsWindow from "./GameSettingsWindow";
import { createDeviceSettingsStore, createLocalAccountSettingsStore, type SettingsStorage } from "./settings-store";

// P2-C11 世界接线：游戏页里的设置窗口。账号设置合同落地前，账号项暂存本地（local 模式），设备项写本地存储。
afterEach(cleanup);

const memoryStorage = (): SettingsStorage => {
  const data = new Map<string, string>();
  return { getItem: (k) => data.get(k) ?? null, setItem: (k, v) => void data.set(k, v) };
};

const open = () => {
  const storage = memoryStorage();
  const stores = { device: createDeviceSettingsStore(storage), accountLocal: createLocalAccountSettingsStore(storage) };
  const onClose = vi.fn();
  render(<GameSettingsWindow {...stores} initial={{ x: 0, y: 0 }} onClose={onClose} />);
  return { ...stores, onClose };
};

const row = (id: string): HTMLElement => document.querySelector(`[data-setting='${id}']`) as HTMLElement;
const goTab = (id: string): void => void fireEvent.click(screen.getByRole("tab", { name: new RegExp(tset(`loc.ui.settings.tab.${id}` as "loc.ui.settings.tab.controls"), "u") }));

describe("游戏页的设置窗口", () => {
  it("账号项标“同步即将开放”，可以改，改了存本地并立刻显示", () => {
    const s = open();
    goTab("controls");
    expect(row("auto_attack").querySelector("[data-scope]")?.textContent).toBe(tset("loc.ui.settings.scope.account_local"));
    const box = within(row("auto_attack")).getByRole("checkbox") as HTMLInputElement;
    expect(box.disabled).toBe(false);
    fireEvent.click(box);
    expect(s.accountLocal.get()["auto_attack"]).toBe(true);
    expect((within(row("auto_attack")).getByRole("checkbox") as HTMLInputElement).checked).toBe(true);
  });

  it("账号项恢复默认：确认后本地账号项回到默认值", () => {
    const s = open();
    goTab("controls");
    fireEvent.click(within(row("auto_attack")).getByRole("checkbox"));
    fireEvent.click(screen.getByRole("button", { name: tset("loc.ui.settings.reset") }));
    const dialog = screen.getByRole("dialog", { name: tset("loc.ui.settings.reset_title") });
    fireEvent.click(within(dialog).getByRole("button", { name: tset("loc.ui.settings.reset_ok") }));
    expect(s.accountLocal.get()["auto_attack"]).toBe(false);
  });

  it("设备项（镜头远近）写设备存储", () => {
    const s = open();
    goTab("camera");
    fireEvent.change(within(row("camera_preset")).getByRole("combobox"), { target: { value: "far" } });
    expect(s.device.get()["camera_preset"]).toBe("far");
  });

  it("关闭按钮报告 onClose", () => {
    const s = open();
    fireEvent.click(screen.getByRole("button", { name: /关闭/u }));
    expect(s.onClose).toHaveBeenCalledTimes(1);
  });
});
