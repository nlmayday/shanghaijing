// @vitest-environment jsdom
import { cleanup, fireEvent, render, screen, within } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import { tm } from "../../../i18n/map";
import type { TeleportRow } from "./teleport-assets";
import { TeleportWindow, type TeleportWindowProps } from "./TeleportWindow";

afterEach(cleanup);

const row = (destinationId: string, over: Partial<TeleportRow> = {}): TeleportRow => ({
  destinationId,
  cost: 71n,
  currencyId: "lingshi",
  block: null,
  offer: { campId: destinationId, destNameKey: `test.camp.${destinationId}`, costLingshi: 71, risk: "huang", discovered: true },
  ...over,
});

const ROWS = [row("hs_camp"), row("cy_camp", { block: "undiscovered", offer: { ...row("cy_camp").offer, discovered: false, costLingshi: 100 } }), row("hub", { block: "combat" })];

const open = (over: Partial<TeleportWindowProps> = {}): TeleportWindowProps => {
  const p: TeleportWindowProps = {
    phase: "ready",
    rows: ROWS,
    selected: null,
    command: { state: "idle" },
    inline: true,
    initial: { x: 0, y: 0 },
    onPick: vi.fn(),
    onConfirm: vi.fn(),
    onCancelConfirm: vi.fn(),
    onDecision: vi.fn(),
    onRetry: vi.fn(),
    onClose: vi.fn(),
    ...over,
  };
  render(<TeleportWindow {...p} />);
  return p;
};

const rows = (): HTMLElement[] => screen.getAllByTestId("teleport-row");

describe("区域传送目的地（UI-MAP-003 的入口列表，P2-C10）", () => {
  it("每个目的地一行：名称、风险、服务端给的费用", () => {
    open();
    expect(rows()).toHaveLength(3);
    const first = rows()[0];
    expect(first?.textContent).toContain("test.camp.hs_camp");
    expect(first?.textContent).toContain(tm("loc.ui.map.risk.huang"));
    expect(first?.textContent).toContain(tm("loc.ui.map.teleport.cost", { amount: 71 }));
    expect(first?.dataset["risk"]).toBe("huang");
  });

  it("未发现的目的地不显示费用，写“未发现”；其他禁止状态写“不可传送”", () => {
    open();
    expect(rows()[1]?.textContent).toContain(tm("loc.ui.map.teleport.row_undiscovered"));
    expect(rows()[1]?.textContent).not.toContain(tm("loc.ui.map.teleport.cost", { amount: 100 }));
    expect(rows()[2]?.textContent).toContain(tm("loc.ui.map.teleport.row_blocked"));
  });

  it("点一行：报告所选目的地；选中后出确认框，按这一行的禁止状态", () => {
    const p = open();
    fireEvent.click(rows()[0] as HTMLElement);
    expect(p.onPick).toHaveBeenCalledWith("hs_camp");
    cleanup();
    open({ selected: "hub" });
    const dialog = screen.getByRole("dialog", { name: tm("loc.ui.map.teleport.title") });
    expect(dialog.textContent).toContain(tm("loc.ui.map.teleport.block.combat"));
  });

  it("确认框确认：带目的地 ID 与请求 ID；取消回到列表", () => {
    const p = open({ selected: "hs_camp" });
    const dialog = screen.getByRole("dialog", { name: tm("loc.ui.map.teleport.title") });
    fireEvent.click(within(dialog).getByRole("button", { name: tm("loc.ui.map.teleport.ok") }));
    expect(p.onConfirm).toHaveBeenCalledWith("hs_camp", expect.any(String));
    expect(p.onDecision).toHaveBeenCalledWith("confirm");
    fireEvent.click(within(dialog).getByRole("button", { name: /取消/u }));
    expect(p.onCancelConfirm).toHaveBeenCalled();
  });

  it("加载、空、错误（可重试）三态", () => {
    open({ phase: "loading" });
    expect(screen.queryAllByTestId("teleport-row")).toHaveLength(0);
    cleanup();
    open({ rows: [] });
    expect(screen.getByText(tm("loc.ui.map.teleport.empty"))).toBeTruthy();
    cleanup();
    const p = open({ phase: "error" });
    expect(screen.getByText(tm("loc.ui.map.teleport.load_failed"))).toBeTruthy();
    fireEvent.click(screen.getByRole("button", { name: /重试/u }));
    expect(p.onRetry).toHaveBeenCalled();
  });
});
