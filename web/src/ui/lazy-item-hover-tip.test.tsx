// @vitest-environment jsdom
// HUD 快捷栏的物品提示（包体积，总指挥 2026-12-26）：卡片懒加载，HUD 挂上后预取；预取完成后悬停与静态版一样立即出卡片，
// 还没加载完时先出说明，卡片到了补上。
import { act, cleanup, fireEvent, render, screen } from "@testing-library/react";
import { afterEach, describe, expect, it } from "vitest";
import type { ItemTip } from "./ItemTipCard";
import { LazyItemHoverTip, prefetchItemTipCard } from "./LazyItemHoverTip";

afterEach(cleanup);

const TIP: ItemTip = { kind: "stack", detail: { name: "一阶归血散", quality: "fan", categoryText: "消耗品", amount: 8, bound: false } };
const mount = () =>
  render(
    <LazyItemHoverTip tip={TIP} extra={<span>按键 4</span>}>
      <button type="button">格</button>
    </LazyItemHoverTip>,
  );

describe("懒加载的物品悬停提示", () => {
  it("卡片还没加载：先出说明，加载完补上卡片", async () => {
    mount();
    fireEvent.pointerEnter(screen.getByRole("button"), { clientX: 10, clientY: 10 });
    expect(screen.getByRole("tooltip").textContent).toContain("按键 4");
    await act(async () => {
      await prefetchItemTipCard();
    });
    expect(screen.getByRole("tooltip").textContent).toContain("消耗品");
  });

  it("预取完成后：悬停立即出卡片与说明", async () => {
    await prefetchItemTipCard();
    mount();
    fireEvent.pointerEnter(screen.getByRole("button"), { clientX: 10, clientY: 10 });
    expect(screen.getByRole("tooltip").textContent).toContain("消耗品");
    expect(screen.getByRole("tooltip").textContent).toContain("按键 4");
  });
});
