// @vitest-environment jsdom
// NPC 服务菜单窗口（P2-C14）：五种状态；可用服务是按钮，不可用的禁用并写原因。
import { cleanup, fireEvent, render, screen } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import type { NpcRowView } from "./npc-menu-model";
import { NpcMenuWindow, type NpcMenuWindowProps } from "./NpcMenuWindow";

afterEach(cleanup);

const ROWS: readonly NpcRowView[] = [
  { serviceId: "svc_wh", label: "仓库", state: "open", reason: "" },
  { serviceId: "svc_bb", label: "出售与回购", state: "blocked", reason: "战斗中不能执行这项操作。" },
  { serviceId: "svc_q", label: "任务", state: "soon", reason: "即将开放" },
];

const open = (over: Partial<NpcMenuWindowProps> = {}) => {
  const onChoose = vi.fn();
  const props: NpcMenuWindowProps = { title: "掌柜", phase: "ready", rows: ROWS, inline: true, initial: { x: 0, y: 0 }, onClose: vi.fn(), onChoose, ...over };
  render(<NpcMenuWindow {...props} />);
  return { onChoose };
};

const state = (): string | null => document.querySelector(".ui-panel")?.getAttribute("data-state") ?? null;

describe("NPC 服务菜单窗口", () => {
  it("正常：标题是 NPC 名；点可用的服务回调它的服务 ID", () => {
    const { onChoose } = open();
    expect(state()).toBe("ready");
    expect(screen.getByRole("region", { name: "掌柜" })).toBeTruthy();
    fireEvent.click(screen.getByRole("button", { name: "仓库" }));
    expect(onChoose).toHaveBeenCalledWith("svc_wh");
  });

  it("不可用的服务禁用并写出原因，点了不回调", () => {
    const { onChoose } = open();
    const blocked = screen.getByRole("button", { name: "出售与回购" });
    expect(blocked.getAttribute("aria-disabled")).toBe("true");
    expect(screen.getByText("战斗中不能执行这项操作。")).toBeTruthy();
    expect(screen.getByText("即将开放")).toBeTruthy();
    fireEvent.click(blocked);
    fireEvent.click(screen.getByRole("button", { name: "任务" }));
    expect(onChoose).not.toHaveBeenCalled();
  });

  it("加载中", () => {
    open({ phase: "loading" });
    expect(state()).toBe("loading");
  });

  it("空：没有可显示的服务", () => {
    open({ rows: [] });
    expect(state()).toBe("empty");
  });

  it("禁用：全部不可用时只写一条原因，被挡的原因优先于“即将开放”，不把几条原因拼在一起", () => {
    open({ rows: ROWS.filter((r) => r.state !== "open") });
    expect(state()).toBe("disabled");
    expect(screen.getByText("战斗中不能执行这项操作。")).toBeTruthy();
    expect(screen.queryByText(/即将开放/u)).toBeNull();
    cleanup();
    open({ rows: ROWS.filter((r) => r.state === "soon") });
    expect(screen.getByText("即将开放")).toBeTruthy();
  });

  it("错误：显示错误文案与重试", () => {
    const onRetry = vi.fn();
    open({ phase: "error", errorText: "离 NPC 太远。", onRetry });
    expect(state()).toBe("error");
    expect(screen.getByText("离 NPC 太远。")).toBeTruthy();
  });
});
