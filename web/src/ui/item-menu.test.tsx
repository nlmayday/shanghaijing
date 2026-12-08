// @vitest-environment jsdom
import { cleanup, fireEvent, render, screen } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import { ItemSlot } from "./ItemSlot";

afterEach(cleanup);

const item = { name: "回春丹", quality: "fan" as const };

describe("物品格右键与双击（P2-C03）", () => {
  it("右键有物品的格：报告视口坐标并拦下浏览器菜单；空格与加载格不报告", () => {
    const onContextMenu = vi.fn();
    render(
      <>
        <ItemSlot view="ready" item={item} onContextMenu={onContextMenu} />
        <ItemSlot view="empty" onContextMenu={onContextMenu} />
      </>,
    );
    const [full, empty] = screen.getAllByRole("button") as [HTMLElement, HTMLElement];
    const allowed = fireEvent.contextMenu(full, { clientX: 120, clientY: 80 });
    expect(allowed).toBe(false);
    expect(onContextMenu).toHaveBeenCalledWith({ x: 120, y: 80 });
    onContextMenu.mockClear();
    fireEvent.contextMenu(empty, { clientX: 1, clientY: 2 });
    expect(onContextMenu).not.toHaveBeenCalled();
  });

  it("双击有物品的格报告一次；空格不报告", () => {
    const onDoubleClick = vi.fn();
    render(
      <>
        <ItemSlot view="ready" item={item} onDoubleClick={onDoubleClick} />
        <ItemSlot view="empty" onDoubleClick={onDoubleClick} />
      </>,
    );
    const [full, empty] = screen.getAllByRole("button") as [HTMLElement, HTMLElement];
    fireEvent.doubleClick(empty);
    expect(onDoubleClick).not.toHaveBeenCalled();
    fireEvent.doubleClick(full);
    expect(onDoubleClick).toHaveBeenCalledTimes(1);
  });
});
