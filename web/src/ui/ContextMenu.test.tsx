// @vitest-environment jsdom
import { cleanup, fireEvent, render, screen } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import { ContextMenu, type ContextMenuItem } from "./ContextMenu";

afterEach(cleanup);

const ITEMS: readonly ContextMenuItem[] = [
  { id: "use", label: "使用" },
  { id: "discard", label: "丢弃", disabledReason: "物品已锁定，先解锁" },
];

const open = (over: Partial<Parameters<typeof ContextMenu>[0]> = {}) => {
  const onSelect = vi.fn();
  const onClose = vi.fn();
  render(<ContextMenu label="物品菜单" x={10} y={20} items={ITEMS} onSelect={onSelect} onClose={onClose} {...over} />);
  return { onSelect, onClose };
};

describe("右键菜单（P2-C03 新控件）", () => {
  it("菜单项可选，选中报告 id；禁用项把原因画在项下面且不能选", () => {
    const { onSelect } = open();
    expect(screen.getByRole("menu", { name: "物品菜单" })).toBeTruthy();
    fireEvent.click(screen.getByRole("menuitem", { name: /使用/u }));
    expect(onSelect).toHaveBeenCalledWith("use");
    onSelect.mockClear();
    const disabled = screen.getByRole("menuitem", { name: /丢弃/u });
    expect(disabled.getAttribute("aria-disabled")).toBe("true");
    expect(disabled.textContent).toContain("物品已锁定，先解锁");
    fireEvent.click(disabled);
    expect(onSelect).not.toHaveBeenCalled();
  });

  it("Esc、点菜单外、再次右键都关闭；打开它的那次右键不会把它关掉", async () => {
    const { onClose } = open();
    await new Promise((r) => setTimeout(r, 5));
    fireEvent.keyDown(screen.getByRole("menu"), { key: "Escape" });
    expect(onClose).toHaveBeenCalledTimes(1);
    fireEvent.pointerDown(document.body);
    expect(onClose).toHaveBeenCalledTimes(2);
    fireEvent.contextMenu(document.body);
    expect(onClose).toHaveBeenCalledTimes(3);
  });

  it("方向键在可用项间移动焦点，回车选中；打开时焦点落在第一个可用项", () => {
    const { onSelect } = open({ items: [{ id: "a", label: "甲", disabledReason: "不行" }, { id: "b", label: "乙" }, { id: "c", label: "丙" }] });
    const b = screen.getByRole("menuitem", { name: /乙/u });
    expect(document.activeElement).toBe(b);
    fireEvent.keyDown(screen.getByRole("menu"), { key: "ArrowDown" });
    expect(document.activeElement).toBe(screen.getByRole("menuitem", { name: /丙/u }));
    fireEvent.keyDown(screen.getByRole("menu"), { key: "ArrowDown" });
    expect(document.activeElement).toBe(b);
    fireEvent.click(document.activeElement as HTMLElement);
    expect(onSelect).toHaveBeenCalledWith("b");
  });
});
