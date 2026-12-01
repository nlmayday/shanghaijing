// @vitest-environment jsdom
import { act, cleanup, render, screen } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it } from "vitest";
import { VirtualList } from "./VirtualList";

const VIEWPORT_PX = 200;
const original = Object.getOwnPropertyDescriptor(HTMLElement.prototype, "clientHeight");

beforeEach(() => {
  Object.defineProperty(HTMLElement.prototype, "clientHeight", { configurable: true, get: () => VIEWPORT_PX });
});

afterEach(() => {
  cleanup();
  if (original) Object.defineProperty(HTMLElement.prototype, "clientHeight", original);
});

const items = Array.from({ length: 10_000 }, (_, i) => `物品 ${i}`);

function renderList() {
  return render(
    <VirtualList view="ready" label="列表" items={items} rowHeightU={20} heightU={200} getKey={(s) => s} renderRow={(s) => <span>{s}</span>} />,
  );
}

describe("虚拟滚动列表（P2-C02）", () => {
  it("一万条只渲染可见行加预留行", () => {
    renderList();
    const rows = screen.getAllByRole("listitem");
    expect(rows.length).toBeGreaterThan(5);
    expect(rows.length).toBeLessThan(40);
    expect(screen.getByText("物品 0")).toBeTruthy();
    expect(rows[0]?.getAttribute("aria-setsize")).toBe("10000");
  });

  it("滚动后换成新位置的行", () => {
    renderList();
    const list = screen.getByRole("list", { name: "列表" });
    act(() => {
      list.scrollTop = 20 * 5000;
      list.dispatchEvent(new Event("scroll"));
    });
    expect(screen.queryByText("物品 0")).toBeNull();
    expect(screen.getByText("物品 5000")).toBeTruthy();
    expect(screen.getAllByRole("listitem").length).toBeLessThan(40);
  });

  it("空与错误状态", () => {
    const { rerender } = render(<VirtualList view="empty" emptyText="没有记录" label="列表" items={[]} rowHeightU={20} heightU={200} renderRow={() => null} />);
    expect(screen.getByText("没有记录")).toBeTruthy();
    rerender(<VirtualList view="error" errorText="读取失败" label="列表" items={[]} rowHeightU={20} heightU={200} renderRow={() => null} />);
    expect(screen.getByRole("alert")).toBeTruthy();
  });
});
