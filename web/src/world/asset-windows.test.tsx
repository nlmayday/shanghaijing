// @vitest-environment jsdom
// 资产窗口开关（背包、角色、仓库、商店）：后端接通对应处理函数之前全部关着，关着时一切照旧——
// 右下系统按钮置灰并提示“即将开放”，B、C 键不开窗口；打开后角色、背包按钮可点，B、C 开关对应窗口。
// 商店只从 NPC 交互打开（必须带商店 ID），没有系统按钮与快捷键。
import { act, cleanup, fireEvent, render, renderHook, screen } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import { SystemButtons } from "../app/panels/hud/SystemButtons";
import config from "./asset-windows.json";
import { ASSET_WINDOW_FLAGS, assetSystemHandlers, keyedPanels, worldSystemHandlers, type AssetWindowFlags } from "./asset-windows";
import { useGameWindows } from "./GameWindows";

const OFF: AssetWindowFlags = { bag: false, character: false, warehouse: false, shop: false, teleport: false, realm: false, quest: false };
const ON: AssetWindowFlags = { bag: true, character: true, warehouse: true, shop: true, teleport: true, realm: true, quest: true };

const press = (code: string): void => {
  act(() => {
    window.dispatchEvent(new KeyboardEvent("keydown", { code }));
  });
};

afterEach(cleanup);

describe("开关配置", () => {
  // 总指挥 2026-12-08：背包与角色装备打开；2026-12-14 仓库（B08）与商店（B10）实机审过打开。
  // 境界（B09）2026-12-15 实机审过（总指挥通过）后打开。
  // 任务窗口（P2-C08，B13）先关着，实机审过后打开。
  it("提交的配置：资产窗口与境界窗口都打开，任务窗口先关着", () => {
    expect(ASSET_WINDOW_FLAGS).toEqual({ ...ON, quest: false });
    expect(config.shop).toBe(true);
  });

  it("快捷键只对已打开开关的窗口生效（地图一直有）", () => {
    expect(keyedPanels(OFF)).toEqual(["map"]);
    expect(keyedPanels(ON)).toEqual(["map", "bag", "character", "realm", "quest"]);
    expect(keyedPanels({ ...OFF, character: true })).toEqual(["map", "character"]);
  });
});

describe("右下系统按钮", () => {
  it("开关关着：角色、背包、技能、商店置灰", () => {
    render(<SystemButtons phase="ready" handlers={assetSystemHandlers(OFF, vi.fn())} />);
    for (const name of ["character", "bag", "skills", "shop"]) expect(screen.getByTestId(`hud-sys-${name}`).getAttribute("aria-disabled")).toBe("true");
  });

  it("开关开着：角色、背包可点，点了开关对应窗口", () => {
    const toggle = vi.fn();
    render(<SystemButtons phase="ready" handlers={assetSystemHandlers(ON, toggle)} />);
    for (const name of ["character", "bag", "skills", "quest"]) {
      const button = screen.getByTestId(`hud-sys-${name}`);
      expect(button.getAttribute("aria-disabled")).toBe("false");
      fireEvent.click(button);
    }
    expect(toggle.mock.calls.map((c) => c[0])).toEqual(["character", "bag", "realm", "quest"]);
  });

  // 齿轮直接打开设置窗口（总指挥 2026-12-25 选 a）；Esc 在没有窗口时照旧开系统菜单，不归这个按钮管。
  it("设置按钮（齿轮）直接开关设置窗口，资产开关关着也可用；按钮上不再标 Esc", () => {
    const toggle = vi.fn();
    render(<SystemButtons phase="ready" handlers={worldSystemHandlers(OFF, toggle)} />);
    const gear = screen.getByTestId("hud-sys-settings");
    expect(gear.getAttribute("aria-disabled")).toBe("false");
    expect(gear.textContent ?? "").not.toContain("Esc");
    fireEvent.click(gear);
    expect(toggle.mock.calls.map((c) => c[0])).toEqual(["settings"]);
    cleanup();
    const toggleOn = vi.fn();
    render(<SystemButtons phase="ready" handlers={worldSystemHandlers(ON, toggleOn)} />);
    fireEvent.click(screen.getByTestId("hud-sys-bag"));
    expect(toggleOn.mock.calls.map((c) => c[0])).toEqual(["bag"]);
  });

  // “商城”是付费外观商城，不是 NPC 商店（总指挥 2026-12-08）：商店开关开着也不接这个按钮，保持“即将开放”。
  it("商城按钮不接 NPC 商店：商店开关开着也置灰", () => {
    render(<SystemButtons phase="ready" handlers={assetSystemHandlers(ON, vi.fn())} />);
    expect(screen.getByTestId("hud-sys-shop").getAttribute("aria-disabled")).toBe("true");
  });
});

describe("B、C 快捷键", () => {
  it("开关关着：按 B、C 不开窗口", () => {
    const { result } = renderHook(() => useGameWindows(true, OFF));
    press("KeyB");
    press("KeyC");
    expect([...result.current.open]).toEqual([]);
  });

  it("开关开着：按 B 打开背包、再按关闭；C 同理", () => {
    const { result } = renderHook(() => useGameWindows(true, ON));
    press("KeyB");
    expect([...result.current.open]).toEqual(["bag"]);
    press("KeyC");
    expect([...result.current.open]).toEqual(["bag", "character"]);
    press("KeyB");
    expect([...result.current.open]).toEqual(["character"]);
    press("KeyC");
    expect([...result.current.open]).toEqual([]);
  });

  it("境界：开关开着按 K 开关境界窗口；关着不响应", () => {
    const on = renderHook(() => useGameWindows(true, ON));
    press("KeyK");
    expect([...on.result.current.open]).toEqual(["realm"]);
    press("KeyK");
    expect([...on.result.current.open]).toEqual([]);
    const off = renderHook(() => useGameWindows(true, OFF));
    press("KeyK");
    expect([...off.result.current.open]).toEqual([]);
  });

  it("任务：开关开着按 L 开关任务窗口；关着不响应", () => {
    const on = renderHook(() => useGameWindows(true, ON));
    press("KeyL");
    expect([...on.result.current.open]).toEqual(["quest"]);
    press("KeyL");
    expect([...on.result.current.open]).toEqual([]);
    const off = renderHook(() => useGameWindows(true, OFF));
    press("KeyL");
    expect([...off.result.current.open]).toEqual([]);
  });

  it("Esc 顺序不变：closeTop 关最近打开的", () => {
    const { result } = renderHook(() => useGameWindows(true, ON));
    press("KeyC");
    press("KeyB");
    act(() => {
      result.current.closeTop();
    });
    expect([...result.current.open]).toEqual(["character"]);
  });

  it("toggle：开关关着的窗口不打开；开着的打开再关闭", () => {
    const off = renderHook(() => useGameWindows(true, OFF));
    act(() => off.result.current.toggle("shop"));
    expect([...off.result.current.open]).toEqual([]);
    const on = renderHook(() => useGameWindows(true, ON));
    act(() => on.result.current.toggle("shop"));
    expect([...on.result.current.open]).toEqual(["shop"]);
    act(() => on.result.current.toggle("shop"));
    expect([...on.result.current.open]).toEqual([]);
  });
});
