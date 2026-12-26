// @vitest-environment jsdom
// 快捷栏物品格悬停：与背包同一个物品提示（堆叠详情），下面接按键、数量与清除说明。
import { cleanup, fireEvent, render, screen } from "@testing-library/react";
import { afterEach, beforeAll, describe, expect, it } from "vitest";
import { th } from "../../../i18n/hud";
import type { ItemTip } from "../../../ui/ItemHoverTip";
import { prefetchItemTipCard } from "../../../ui/LazyItemHoverTip";
import { HotbarCell } from "./HotbarCell";
import type { HudHotbarCell } from "./hotbar-types";

afterEach(cleanup);
// 物品卡片懒加载（HUD 分包减重）：HUD 挂上后会预取，这里先预取，悬停即出与原来一致。
beforeAll(async () => {
  await prefetchItemTipCard();
});

const TIP: ItemTip = { kind: "stack", detail: { name: "一阶归血散", quality: "fan", categoryText: "消耗品", amount: 8, bound: false } };
const noop = (): void => undefined;
const mount = (cell: HudHotbarCell, reason: string | null = null) =>
  render(<HotbarCell keyName="4" cell={cell} reason={reason} onDropItem={noop} onPress={noop} onClear={noop} onHint={noop} />);

describe("快捷栏物品提示", () => {
  it("悬停显示物品详情与按键说明", () => {
    mount({ templateId: "pill", name: "一阶归血散", count: 8, pending: false, tip: TIP });
    fireEvent.pointerEnter(screen.getByTestId("hotbar-cell-4"), { clientX: 400, clientY: 600 });
    const tip = screen.getByRole("tooltip");
    expect(tip.textContent).toContain("消耗品");
    expect(tip.textContent).toContain(th("loc.ui.hud.hotbar.tip_key", { key: "4" }));
    expect(tip.textContent).toContain(th("loc.ui.hud.hotbar.clear_hint"));
  });

  it("背包里已没有这个物品（没有详情）时只显示名字与按键说明", () => {
    mount({ templateId: "pill", name: "一阶归血散", count: 0, pending: false });
    fireEvent.pointerEnter(screen.getByTestId("hotbar-cell-4"), { clientX: 400, clientY: 600 });
    expect(screen.getByRole("tooltip").textContent).toContain("一阶归血散");
  });

  it("原因条显示时不出提示", () => {
    mount({ templateId: "pill", name: "一阶归血散", count: 8, pending: false, tip: TIP }, "x");
    fireEvent.pointerEnter(screen.getByTestId("hotbar-cell-4"), { clientX: 400, clientY: 600 });
    expect(screen.queryByRole("tooltip")).toBeNull();
  });
});
