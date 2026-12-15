// @vitest-environment jsdom
// 仓库两侧的物品格悬停都出同一个物品提示。
import { cleanup, fireEvent, render, screen, within } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import type { ItemTip } from "../../../ui/ItemHoverTip";
import { WarehouseWindow } from "./WarehouseWindow";
import type { WarehouseItem, WarehouseView } from "./warehouse-model";

afterEach(cleanup);

const tip = (name: string): ItemTip => ({ kind: "stack", detail: { name, quality: "fan", categoryText: `类别-${name}`, amount: 3, bound: false } });
const item = (instanceId: string, name: string): WarehouseItem => ({ instanceId, name, quality: "fan", category: "material", count: 3, bound: false, locked: false, tip: tip(name) });
const side = (items: WarehouseItem[]): WarehouseView => ({ capacity: { used: items.length, total: 10, sources: [] }, items });

describe("仓库物品提示", () => {
  it("仓库侧与背包侧的物品格悬停都出提示", () => {
    render(
      <WarehouseWindow kind="character" phase="ready" warehouse={side([item("w1", "青石砂")])} bag={side([item("b1", "妖兽骨")])} conflict={false} closedReason={null} inline initial={{ x: 0, y: 0 }} onClose={vi.fn()} onStore={vi.fn()} onTake={vi.fn()} onSort={vi.fn()} />,
    );
    fireEvent.pointerEnter(within(screen.getByTestId("wh-grid-warehouse")).getByRole("button", { name: /青石砂/u }), { clientX: 5, clientY: 5 });
    expect(screen.getByRole("tooltip").textContent).toContain("类别-青石砂");
    fireEvent.pointerLeave(within(screen.getByTestId("wh-grid-warehouse")).getByRole("button", { name: /青石砂/u }));
    fireEvent.pointerEnter(within(screen.getByTestId("wh-grid-bag")).getByRole("button", { name: /妖兽骨/u }), { clientX: 5, clientY: 5 });
    expect(screen.getByRole("tooltip").textContent).toContain("类别-妖兽骨");
  });
});
