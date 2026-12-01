// @vitest-environment jsdom
import { cleanup, fireEvent, render, screen } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import { ItemSlot } from "./ItemSlot";

afterEach(cleanup);

/** jsdom 没有 DataTransfer：用一个最小的替身。 */
function transfer(): DataTransfer {
  const data = new Map<string, string>();
  return {
    setData: (k: string, v: string) => void data.set(k, v),
    getData: (k: string) => data.get(k) ?? "",
    effectAllowed: "none",
    dropEffect: "none",
  } as unknown as DataTransfer;
}

const item = { name: "青锋剑", quality: "ling" as const };

describe("物品格拖放（P1-C19）", () => {
  it("把有物品的格拖到另一格：报告来源格与目标格；目标格拖入时高亮、离开或放下后取消", () => {
    const onMove = vi.fn();
    render(
      <>
        <ItemSlot view="ready" item={item} slotId="bag-1" onMoveItem={onMove} />
        <ItemSlot view="empty" slotId="bag-2" onMoveItem={onMove} />
      </>,
    );
    const [from, to] = screen.getAllByRole("button") as [HTMLElement, HTMLElement];
    expect(from.getAttribute("draggable")).toBe("true");
    const dt = transfer();
    fireEvent.dragStart(from, { dataTransfer: dt });
    fireEvent.dragEnter(to, { dataTransfer: dt });
    fireEvent.dragOver(to, { dataTransfer: dt });
    expect(to.dataset["dropOver"]).toBe("true");
    fireEvent.drop(to, { dataTransfer: dt });
    expect(onMove).toHaveBeenCalledWith("bag-1", "bag-2");
    expect(to.dataset["dropOver"]).toBeUndefined();
  });

  it("空格、锁定物品、禁用格不能拖起；拖到自己身上不报告", () => {
    const onMove = vi.fn();
    render(
      <>
        <ItemSlot view="empty" slotId="a" onMoveItem={onMove} />
        <ItemSlot view="ready" item={{ ...item, locked: true }} slotId="b" onMoveItem={onMove} />
        <ItemSlot view="disabled" item={item} disabledReason="托管中" slotId="c" onMoveItem={onMove} />
        <ItemSlot view="ready" item={item} slotId="d" onMoveItem={onMove} />
      </>,
    );
    const [a, b, c, d] = screen.getAllByRole("button") as HTMLElement[];
    for (const el of [a, b, c]) expect(el?.getAttribute("draggable")).not.toBe("true");
    const dt = transfer();
    fireEvent.dragStart(d as HTMLElement, { dataTransfer: dt });
    fireEvent.drop(d as HTMLElement, { dataTransfer: dt });
    expect(onMove).not.toHaveBeenCalled();
  });
});
