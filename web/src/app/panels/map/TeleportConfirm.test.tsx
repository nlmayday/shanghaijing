// @vitest-environment jsdom
import { cleanup, fireEvent, render, screen, within } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import { tm } from "../../../i18n/map";
import { TeleportConfirm, type TeleportConfirmProps } from "./TeleportConfirm";
import { OFFER } from "./test-helpers";

afterEach(cleanup);

const open = (over: Partial<TeleportConfirmProps> = {}): TeleportConfirmProps => {
  const p: TeleportConfirmProps = { offer: OFFER, block: null, command: { state: "idle" }, inline: true, onDecision: vi.fn(), onConfirm: vi.fn(), onCancel: vi.fn(), ...over };
  render(<TeleportConfirm {...p} />);
  return p;
};

const dialog = (): HTMLElement => screen.getByRole("dialog", { name: tm("loc.ui.map.teleport.title") });
const ok = (): HTMLElement => within(dialog()).getByRole("button", { name: tm("loc.ui.map.teleport.ok") });

describe("传送确认（UI-MAP-003）", () => {
  it("列出目的地、费用、风险；费用数字原样取服务端视图", () => {
    open({ offer: { ...OFFER, costLingshi: 173 } });
    expect(dialog().closest("[data-screen='UI-MAP-003']")).not.toBeNull();
    expect(dialog().querySelector("[data-fact='object']")?.textContent).toContain("test.camp.hub_station");
    expect(dialog().querySelector("[data-fact='cost']")?.textContent).toContain(tm("loc.ui.map.teleport.cost", { amount: 173 }));
    expect(dialog().textContent).toContain(tm("loc.ui.map.risk.safe"));
  });

  it("确认：报告决定并带上营地 ID 与请求 ID；取消只报告决定", () => {
    const p = open();
    fireEvent.click(ok());
    expect(p.onDecision).toHaveBeenCalledWith("confirm");
    expect(p.onConfirm).toHaveBeenCalledWith("hub_station", expect.any(String));
    cleanup();
    const q = open();
    fireEvent.click(within(dialog()).getByRole("button", { name: /取消/u }));
    expect(q.onDecision).toHaveBeenCalledWith("cancel");
    expect(q.onConfirm).not.toHaveBeenCalled();
  });

  it("目的地未发现：确认禁用并说明", () => {
    const p = open({ offer: { ...OFFER, discovered: false } });
    expect(dialog().textContent).toContain(tm("loc.ui.map.teleport.block.undiscovered"));
    fireEvent.click(ok());
    expect(p.onConfirm).not.toHaveBeenCalled();
  });

  it("战斗中：确认禁用并说明", () => {
    const p = open({ block: "combat" });
    expect(dialog().textContent).toContain(tm("loc.ui.map.teleport.block.combat"));
    fireEvent.click(ok());
    expect(p.onConfirm).not.toHaveBeenCalled();
  });

  it("失败：提示原因并写明未扣除灵石", () => {
    open({ command: { state: "error", errorText: "目的地正在关闭" } });
    expect(dialog().textContent).toContain(tm("loc.ui.map.teleport.failed", { reason: "目的地正在关闭" }));
    expect(tm("loc.ui.map.teleport.failed", { reason: "x" })).toContain("未扣除灵石");
  });
});
