// @vitest-environment jsdom
// NPC 服务菜单窗口（P2-C14）：五种状态；可用服务是按钮，不可用的禁用并写原因。
import { cleanup, fireEvent, render, screen } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import { rid } from "../../../assets/manifest";
import type { NpcRowView } from "./npc-menu-model";
import { NpcMenuWindow, type NpcMenuWindowProps } from "./NpcMenuWindow";

afterEach(cleanup);

const ROWS: readonly NpcRowView[] = [
  { serviceId: "svc_wh", label: "仓库", state: "open", tag: "", reason: "" },
  { serviceId: "svc_bb", label: "出售与回购", state: "blocked", tag: "战斗中", reason: "战斗中不能办理，脱离战斗后再试。" },
  { serviceId: "svc_q", label: "任务", state: "soon", tag: "即将开放", reason: "这项服务即将开放。" },
];

const open = (over: Partial<NpcMenuWindowProps> = {}) => {
  const onChoose = vi.fn();
  const props: NpcMenuWindowProps = { title: "掌柜", greeting: "客官要办点什么？", bust: null, phase: "ready", rows: ROWS, inline: true, initial: { x: 0, y: 0 }, onClose: vi.fn(), onChoose, ...over };
  render(<NpcMenuWindow {...props} />);
  return { onChoose };
};

const state = (): string | null => document.querySelector(".ui-panel")?.getAttribute("data-state") ?? null;

describe("NPC 服务菜单窗口", () => {
  it("正常：标题是 NPC 名，上方是招呼语，下面一行一个选项；点可用的服务回调它的服务 ID", () => {
    const { onChoose } = open();
    expect(state()).toBe("ready");
    expect(screen.getByRole("region", { name: "掌柜" })).toBeTruthy();
    expect(screen.getByText("客官要办点什么？")).toBeTruthy();
    expect(screen.getAllByRole("menuitem")).toHaveLength(3);
    fireEvent.click(screen.getByRole("menuitem", { name: /仓库/u }));
    expect(onChoose).toHaveBeenCalledWith("svc_wh");
  });

  it("不可用的选项禁用：行尾只写短标签，完整原因在悬停提示里；点了不回调", () => {
    const { onChoose } = open();
    const blocked = screen.getByRole("menuitem", { name: /出售与回购/u });
    expect(blocked.getAttribute("aria-disabled")).toBe("true");
    expect(blocked.textContent).toContain("战斗中");
    expect(screen.queryByText("战斗中不能办理，脱离战斗后再试。")).toBeNull();
    fireEvent.focus(blocked);
    expect(screen.getByRole("tooltip").textContent).toBe("战斗中不能办理，脱离战斗后再试。");
    fireEvent.click(blocked);
    fireEvent.click(screen.getByRole("menuitem", { name: /任务/u }));
    expect(onChoose).not.toHaveBeenCalled();
  });

  // 巡检 2026-12-29（总指挥裁定 8）：选项列表末尾固定一行“离开”，点了关窗；没有服务的 NPC 也有。
  it("给了离开文案：选项末尾固定一行“离开”，点了关窗；没有服务的 NPC 也显示", () => {
    const onClose = vi.fn();
    open({ leaveLabel: "离开", onClose });
    const leave = screen.getByRole("button", { name: "离开" });
    const menu = screen.getByRole("menu");
    expect(menu.compareDocumentPosition(leave) & Node.DOCUMENT_POSITION_FOLLOWING).toBeTruthy();
    fireEvent.click(leave);
    expect(onClose).toHaveBeenCalledTimes(1);
    cleanup();
    open({ rows: [], leaveLabel: "离开" });
    expect(screen.getByRole("button", { name: "离开" })).toBeTruthy();
  });

  it("加载中", () => {
    open({ phase: "loading" });
    expect(state()).toBe("loading");
  });

  it("没有服务的 NPC（w01 v3 的任务 NPC）：只显示问候，不出空菜单、不写“没有可办理的事项”", () => {
    open({ rows: [], title: "阿绫", greeting: "山门里的事，问我就对了。" });
    expect(state()).toBe("ready");
    expect(screen.getByText("山门里的事，问我就对了。")).toBeTruthy();
    expect(screen.queryByRole("menu")).toBeNull();
    expect(screen.queryByText("这位 NPC 现在没有可办理的事项。")).toBeNull();
  });

  it("全部不可用时照常显示招呼语和全部选项（灰），下面只写一条总原因，被挡的优先于“即将开放”", () => {
    open({ rows: ROWS.filter((r) => r.state !== "open") });
    expect(document.querySelector(".npc-dialog")?.getAttribute("data-all-closed")).toBe("true");
    expect(screen.getByText("客官要办点什么？")).toBeTruthy();
    const items = screen.getAllByRole("menuitem");
    expect(items).toHaveLength(2);
    for (const it of items) expect(it.getAttribute("aria-disabled")).toBe("true");
    expect(screen.getByText("战斗中不能办理，脱离战斗后再试。")).toBeTruthy();
    expect(screen.queryByText("这项服务即将开放。")).toBeNull();
    cleanup();
    open({ rows: ROWS.filter((r) => r.state === "soon") });
    expect(screen.getByText("客官要办点什么？")).toBeTruthy();
    expect(screen.getByRole("menuitem", { name: /任务/u }).getAttribute("aria-disabled")).toBe("true");
    expect(screen.getByText("这项服务即将开放。")).toBeTruthy();
  });

  it("有可用服务时不写总原因", () => {
    open();
    expect(document.querySelector(".npc-dialog")?.getAttribute("data-all-closed")).toBe("false");
    expect(document.querySelector(".npc-dialog__note")).toBeNull();
  });

  it("给了立绘 ID 左边出半身立绘位（按资源 ID 加载）；没给不留位", () => {
    open({ bust: rid("CHR_NPC_QH01_BUST_V001") });
    expect(document.querySelector(".npc-dialog__bust")?.getAttribute("data-asset-id")).toBe("CHR_NPC_QH01_BUST_V001");
    cleanup();
    open({ bust: null });
    expect(document.querySelector(".npc-dialog__bust")).toBeNull();
  });

  it("错误：显示错误文案与重试", () => {
    const onRetry = vi.fn();
    open({ phase: "error", errorText: "离 NPC 太远。", onRetry });
    expect(state()).toBe("error");
    expect(screen.getByText("离 NPC 太远。")).toBeTruthy();
  });
});
