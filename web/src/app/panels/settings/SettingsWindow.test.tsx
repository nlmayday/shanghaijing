// @vitest-environment jsdom
import { cleanup, fireEvent, render, screen, within } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import { tset, tsetMaybe } from "../../../i18n/settings";
import { tt } from "../../../i18n/tutorial";
import { defaultValues, SETTING_DEFS, type SettingCategory } from "./settings-model";
import { createDeviceSettingsStore, DEVICE_SETTINGS_KEY, type SettingsStorage } from "./settings-store";
import { SettingsWindow, type SettingsWindowProps } from "./SettingsWindow";

afterEach(cleanup);

const memoryStorage = (): SettingsStorage & { readonly data: Map<string, string> } => {
  const data = new Map<string, string>();
  return { data, getItem: (k) => data.get(k) ?? null, setItem: (k, v) => void data.set(k, v) };
};

const accountDefaults = Object.fromEntries(SETTING_DEFS.filter((d) => d.scope === "account").map((d) => [d.id, d.defaultValue]));

const props = (over: Partial<SettingsWindowProps> = {}): SettingsWindowProps => ({
  phase: "ready",
  account: accountDefaults,
  accountPending: [],
  device: createDeviceSettingsStore(memoryStorage()),
  help: { view: "ready", entries: [{ flowId: "f1", titleKey: "test.help.f1", descKey: "test.help.f1.desc", state: "done" }], onReplay: vi.fn() },
  inline: true,
  initial: { x: 0, y: 0 },
  onClose: vi.fn(),
  onAccountChange: vi.fn(),
  onAccountReset: vi.fn(),
  ...over,
});

const open = (over: Partial<SettingsWindowProps> = {}): SettingsWindowProps => {
  const p = props(over);
  render(<SettingsWindow {...p} />);
  return p;
};

const win = (): HTMLElement => screen.getByRole("dialog", { name: tset("loc.ui.settings.title") });
const goTab = (id: SettingCategory | "help"): void => {
  fireEvent.click(screen.getByRole("tab", { name: new RegExp(tset(`loc.ui.settings.tab.${id}`), "u") }));
};
const row = (id: string): HTMLElement => win().querySelector(`[data-setting='${id}']`) as HTMLElement;
const toggle = (id: string): HTMLInputElement => within(row(id)).getByRole("checkbox") as HTMLInputElement;

describe("设置窗口（UI-SET-001）", () => {
  it("四个分类加帮助一栏；社交与通知不渲染", () => {
    open();
    expect(win().querySelector("[data-screen='UI-SET-001']")).not.toBeNull();
    const tabs = screen.getAllByRole("tab").map((t) => t.textContent);
    expect(tabs).toEqual((["graphics", "audio", "controls", "camera", "access", "help"] as const).map((id) => tset(`loc.ui.settings.tab.${id}`)));
    expect(screen.queryByText(/社交|通知/u)).toBeNull();
  });

  it("每一项都标明“账号同步”或“仅本设备”", () => {
    open();
    for (const cat of ["graphics", "audio", "controls", "camera", "access"] as const) {
      goTab(cat);
      for (const def of SETTING_DEFS.filter((d) => d.category === cat)) {
        expect(row(def.id), def.id).not.toBeNull();
        expect(row(def.id).querySelector("[data-scope]")?.textContent, def.id).toBe(tset(`loc.ui.settings.scope.${def.scope}`));
      }
    }
  });

  it("操作分类：点地移动、选中后自动普攻（默认开启，总指挥 2026-12-26）；没有摇杆项（手机 P9）", () => {
    open({ initialTab: "controls" });
    expect(toggle("click_move").checked).toBe(true);
    expect(toggle("auto_attack").checked).toBe(true);
    expect(row("joystick")).toBeNull();
  });

  it("操作分类有快捷键只读列表（没有改键输入），并说明改键后续开放", () => {
    open();
    goTab("controls");
    const list = within(win()).getByTestId("settings-hotkeys");
    expect(within(list).getAllByRole("row").length).toBeGreaterThanOrEqual(15);
    expect(list.querySelector("input, select, button")).toBeNull();
    expect(win().textContent).toContain(tset("loc.ui.settings.hotkeys.rebind_later"));
    expect(screen.getByTestId("settings-rebind-unopened").querySelector(".ui-unopened__tag")).not.toBeNull();
    // 背包、角色、回城都已接上（背包与角色窗口 2026-12-08 打开），不再标“即将开放”。
    expect(list.querySelector("[data-action='bag']")?.textContent).not.toContain(tset("loc.ui.settings.hotkeys.coming_soon"));
    expect(list.querySelector("[data-action='recall']")?.textContent).not.toContain(tset("loc.ui.settings.hotkeys.coming_soon"));
    expect(list.querySelector("[data-action='map']")?.textContent).not.toContain(tset("loc.ui.settings.hotkeys.coming_soon"));
    expect(list.querySelector("[data-action='attack']")?.textContent).not.toContain(tset("loc.ui.settings.hotkeys.coming_soon"));
  });

  it("镜头档位标“试用”", () => {
    open();
    goTab("camera");
    const row = win().querySelector("[data-setting='camera_preset']");
    expect(row?.textContent).toContain(tset("loc.ui.settings.trial"));
  });

  it("账号同步的项只报告意图，本地显示不变，等服务端给新值", () => {
    const p = open({ initialTab: "controls" });
    fireEvent.click(toggle("auto_attack"));
    expect(p.onAccountChange).toHaveBeenCalledWith("auto_attack", false);
    expect(toggle("auto_attack").checked).toBe(true);
  });

  it("已提交未回执的账号项显示“同步中”；提交失败显示未保存与原因", () => {
    open({ initialTab: "controls", accountPending: ["auto_attack"], accountError: "网络超时" });
    expect(within(row("auto_attack")).getByText(tset("loc.ui.settings.syncing"))).toBeTruthy();
    expect(screen.getByRole("alert").textContent).toContain("网络超时");
  });

  it("账号设置还没取到：账号项禁用并说明，设备项照常可改", () => {
    open({ initialTab: "controls", account: null });
    expect(toggle("auto_attack").disabled).toBe(true);
    expect(within(row("auto_attack")).getByText(tset("loc.ui.settings.account_unavailable"))).toBeTruthy();
  });

  it("仅本设备的项写本地存储，界面立刻变", () => {
    const storage = memoryStorage();
    open({ device: createDeviceSettingsStore(storage), initialTab: "graphics" });
    const select = within(row("quality")).getByRole("combobox") as HTMLSelectElement;
    fireEvent.change(select, { target: { value: "low" } });
    expect(select.value).toBe("low");
    expect(storage.data.get(DEVICE_SETTINGS_KEY)).toContain("low");
  });

  it("画面分类写明危险预警与敌我关系标识始终显示；没有能关掉它们的项", () => {
    open();
    expect(win().textContent).toContain(tset("loc.ui.settings.protected"));
    for (const cat of ["graphics", "audio", "controls", "camera", "access"] as const) {
      goTab(cat);
      const labels = [...win().querySelectorAll("[data-setting] .settings-row__label")].map((x) => x.textContent ?? "");
      for (const l of labels) expect(l, l).not.toMatch(/预警|敌我|风险等级/u);
    }
  });

  it("恢复默认：先用确认框列出将被重置的项与范围，确认后设备项重置、账号项报告意图", () => {
    const storage = memoryStorage();
    const device = createDeviceSettingsStore(storage);
    device.set("vol_master", 10);
    const p = open({ device, initialTab: "audio" });
    fireEvent.click(screen.getByRole("button", { name: tset("loc.ui.settings.reset") }));
    const dialog = screen.getByRole("dialog", { name: tset("loc.ui.settings.reset_title") });
    for (const def of SETTING_DEFS.filter((d) => d.category === "audio")) expect(dialog.textContent).toContain(tsetMaybe(`loc.ui.settings.item.${def.id}`));
    expect(dialog.textContent).toContain(tset("loc.ui.settings.scope.device"));
    fireEvent.click(within(dialog).getByRole("button", { name: tset("loc.ui.settings.reset_ok") }));
    expect(device.get()["vol_master"]).toBe(defaultValues()["vol_master"]);
    expect(p.onAccountReset).not.toHaveBeenCalled();
    expect(screen.queryByRole("dialog", { name: tset("loc.ui.settings.reset_title") })).toBeNull();

    goTab("controls");
    fireEvent.click(screen.getByRole("button", { name: tset("loc.ui.settings.reset") }));
    const d2 = screen.getByRole("dialog", { name: tset("loc.ui.settings.reset_title") });
    expect(d2.textContent).toContain(tset("loc.ui.settings.scope.account"));
    fireEvent.click(within(d2).getByRole("button", { name: tset("loc.ui.settings.reset_ok") }));
    expect(p.onAccountReset).toHaveBeenCalledWith(SETTING_DEFS.filter((d) => d.category === "controls").map((d) => d.id));
  });

  it("取消恢复默认：什么都不改", () => {
    const device = createDeviceSettingsStore(memoryStorage());
    device.set("vol_master", 10);
    open({ device, initialTab: "audio" });
    fireEvent.click(screen.getByRole("button", { name: tset("loc.ui.settings.reset") }));
    fireEvent.click(screen.getByRole("button", { name: /取消/u }));
    expect(device.get()["vol_master"]).toBe(10);
  });

  it("帮助一栏放教学重看列表（TutorialHelp）", () => {
    const p = open({ initialTab: "help" });
    expect(screen.getByTestId("tutorial-help-f1")).toBeTruthy();
    fireEvent.click(within(screen.getByTestId("tutorial-help-f1")).getByRole("button", { name: tt("loc.ui.tutorial.help.replay") }));
    expect(p.help.onReplay).toHaveBeenCalledWith("f1");
  });

  it("加载、错误、禁用三种状态", () => {
    const { rerender } = render(<SettingsWindow {...props({ phase: "loading" })} />);
    expect(win().querySelector("[data-state='loading']")).not.toBeNull();
    rerender(<SettingsWindow {...props({ phase: "error", errorText: "读取失败", onRetry: vi.fn() })} />);
    expect(win().textContent).toContain("读取失败");
    rerender(<SettingsWindow {...props({ phase: "disabled", disabledReason: "正在切换地图" })} />);
    expect(win().textContent).toContain("正在切换地图");
  });

  it("账号项模式默认是 server：行上标“账号同步”", () => {
    open({ initialTab: "controls" });
    expect(row("auto_attack").querySelector("[data-scope]")?.textContent).toBe(tset("loc.ui.settings.scope.account"));
    expect(win().textContent).toContain(tset("loc.ui.settings.scope_legend"));
  });

  it("账号项模式 local（合同落地前暂存本地）：行上标“同步即将开放”，说明改为暂存本机；改动照常报告给调用方", () => {
    const p = open({ initialTab: "controls", accountMode: "local" });
    expect(row("auto_attack").querySelector("[data-scope]")?.textContent).toBe(tset("loc.ui.settings.scope.account_local"));
    expect(row("auto_attack").querySelector("[data-scope]")?.textContent).not.toBe(tset("loc.ui.settings.scope.account"));
    expect(win().textContent).toContain(tset("loc.ui.settings.scope_legend_local"));
    fireEvent.click(toggle("auto_attack"));
    expect(p.onAccountChange).toHaveBeenCalledWith("auto_attack", false);
    goTab("graphics");
    expect(row("quality").querySelector("[data-scope]")?.textContent).toBe(tset("loc.ui.settings.scope.device"));
  });

  it("local 模式的恢复默认确认框也标“同步即将开放”", () => {
    open({ initialTab: "controls", accountMode: "local" });
    fireEvent.click(screen.getByRole("button", { name: tset("loc.ui.settings.reset") }));
    const dialog = screen.getByRole("dialog", { name: tset("loc.ui.settings.reset_title") });
    expect(dialog.textContent).toContain(tset("loc.ui.settings.scope.account_local"));
    expect(dialog.textContent).not.toContain(tset("loc.ui.settings.scope.account"));
  });
});

describe("可访问性页（UI-SET-003）", () => {
  it("写明预警与危险范围不能关闭；有实时预览（预警提示、敌我色、正文），改设置立即作用到页面根节点", () => {
    open();
    goTab("access");
    expect(win().textContent).toContain(tset("loc.ui.settings.access_protected"));
    const preview = win().querySelector("[data-testid='settings-access-preview']");
    expect(preview).not.toBeNull();
    expect(preview?.querySelector("[data-testid='hud-danger']")).not.toBeNull();
    fireEvent.change(within(row("font_scale")).getByRole("combobox"), { target: { value: "130" } });
    expect(document.documentElement.dataset["fontScale"]).toBe("130");
    fireEvent.change(within(row("font_scale")).getByRole("combobox"), { target: { value: "100" } });
  });
});

// UI-SET-002 后一半：操作页里进 HUD 布局编辑（只存本机，标同步未开放）；游戏页给了回调才有入口。
describe("HUD 布局编辑入口", () => {
  it("操作页有“编辑 HUD 布局”，写明同步未开放；点了交给调用方", () => {
    const onEditHudLayout = vi.fn();
    open({ initialTab: "controls", onEditHudLayout });
    const entry = screen.getByTestId("settings-hud-layout");
    expect(entry.textContent).toContain(tset("loc.ui.settings.hud_layout.sync_off"));
    fireEvent.click(within(entry).getByRole("button", { name: tset("loc.ui.settings.hud_layout.edit") }));
    expect(onEditHudLayout).toHaveBeenCalledTimes(1);
  });

  it("没给回调（样张页、登录前）不显示入口", () => {
    open({ initialTab: "controls" });
    expect(screen.queryByTestId("settings-hud-layout")).toBeNull();
  });
});


// UI 逐屏第 6 条（总指挥 2026-12-30）：设置列表在半行处被截断，看不出还能往下滚。内容超出时滚动区打 data-overflow（底部渐隐，同功法页）。
describe("设置列表超出时看得出能滚", () => {
  const restore: (() => void)[] = [];
  afterEach(() => restore.splice(0).forEach((r) => r()));

  it("内容高于滚动区：打标记；没超出：不打", () => {
    const dims = { scrollHeight: 900, clientHeight: 300 };
    for (const key of ["scrollHeight", "clientHeight"] as const) {
      const before = Object.getOwnPropertyDescriptor(HTMLElement.prototype, key);
      Object.defineProperty(HTMLElement.prototype, key, { configurable: true, get: () => dims[key] });
      restore.push(() => (before === undefined ? Reflect.deleteProperty(HTMLElement.prototype, key) : Object.defineProperty(HTMLElement.prototype, key, before)));
    }
    open();
    expect(document.querySelector(".settings__scroll")?.hasAttribute("data-overflow")).toBe(true);
    cleanup();
    dims.scrollHeight = 300;
    open();
    expect(document.querySelector(".settings__scroll")?.hasAttribute("data-overflow")).toBe(false);
  });
});
