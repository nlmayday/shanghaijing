// @vitest-environment jsdom
import { act, cleanup, fireEvent, render, screen, within } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import { tset } from "../../../i18n/settings";
import GameSettingsWindow, { type TutorialHelpSource, type TutorialHelpSnapshot } from "./GameSettingsWindow";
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

  it("帮助页（P2-B15）：打开时向服务端要教学列表；列表到了按服务端的状态显示，点重看发重看", () => {
    let snap: TutorialHelpSnapshot = { help: { phase: "idle", entries: [] }, replayingId: null };
    const listeners = new Set<() => void>();
    const set = (next: TutorialHelpSnapshot): void => {
      snap = next;
      listeners.forEach((l) => l());
    };
    const source: TutorialHelpSource = {
      get: () => snap,
      subscribe: (l) => {
        listeners.add(l);
        return () => listeners.delete(l);
      },
      requestHelp: vi.fn(() => set({ ...snap, help: { phase: "loading", entries: [] } })),
      replay: vi.fn(),
    };
    const storage = memoryStorage();
    render(<GameSettingsWindow device={createDeviceSettingsStore(storage)} accountLocal={createLocalAccountSettingsStore(storage)} tutorial={source} initial={{ x: 0, y: 0 }} onClose={vi.fn()} />);
    expect(source.requestHelp).not.toHaveBeenCalled();
    goTab("help");
    expect(source.requestHelp).toHaveBeenCalledTimes(1);
    act(() => set({ help: { phase: "ready", entries: [{ flowId: "tut_forced", titleKey: "loc.ui.tutorial.help.title", state: "done", canReplay: true }] }, replayingId: null }));
    const rowEl = screen.getByTestId("tutorial-help-tut_forced");
    fireEvent.click(within(rowEl).getByRole("button"));
    expect(source.replay).toHaveBeenCalledWith("tut_forced");
  });

  it("帮助页取列表失败：错误态，重试再要一次", () => {
    const failed: TutorialHelpSnapshot = { help: { phase: "error", entries: [] }, replayingId: null };
    const source: TutorialHelpSource = { get: () => failed, subscribe: () => () => undefined, requestHelp: vi.fn(), replay: vi.fn() };
    const storage = memoryStorage();
    render(<GameSettingsWindow device={createDeviceSettingsStore(storage)} accountLocal={createLocalAccountSettingsStore(storage)} tutorial={source} initial={{ x: 0, y: 0 }} onClose={vi.fn()} />);
    goTab("help");
    fireEvent.click(screen.getByRole("button", { name: /重试/u }));
    expect(source.requestHelp).toHaveBeenCalledTimes(2);
  });
});
