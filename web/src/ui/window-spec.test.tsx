// @vitest-environment jsdom
import { cleanup, fireEvent, render, screen, within } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import { Panel } from "./Panel";
import { Tabs } from "./Tabs";
import { HelpTip, IconButton, SegmentFilter, SlotGrid, WindowToolbar } from "./WindowParts";

afterEach(cleanup);

// 窗口通用规格（WINDOW_SPEC.md）：说明收进标题旁的“?”，工具条一行，格子区统一格子，页签小。
describe("窗口通用规格的通用控件", () => {
  it("标题旁的“?”：聚焦即显示说明，正文里不出现说明文字", () => {
    const { container } = render(
      <Panel view="ready" title="仓库" help="点背包里的物品存入仓库">
        <p>正文</p>
      </Panel>,
    );
    const header = container.querySelector(".ui-panel__header") as HTMLElement;
    const help = screen.getByRole("button", { name: "说明" });
    expect(header.contains(help)).toBe(true);
    expect(screen.queryByText("点背包里的物品存入仓库")).toBeNull();
    fireEvent.focus(help);
    expect(screen.getByRole("tooltip").textContent).toBe("点背包里的物品存入仓库");
  });

  it("没有说明时标题栏不放“?”", () => {
    render(<Panel view="ready" title="角色" />);
    expect(screen.queryByRole("button", { name: "说明" })).toBeNull();
  });

  it("HelpTip 单独用：按钮带无障碍名“说明”", () => {
    render(<HelpTip text="词条档位说明" />);
    fireEvent.focus(screen.getByRole("button", { name: "说明" }));
    expect(screen.getByRole("tooltip").textContent).toBe("词条档位说明");
  });

  it("图标按钮：只有图标，无障碍名与悬停提示取 label，按下回调", () => {
    const onPress = vi.fn();
    render(<IconButton icon="sort" label="整理" onPress={onPress} />);
    const b = screen.getByRole("button", { name: "整理" });
    expect(b.textContent).toBe("");
    fireEvent.click(b);
    expect(onPress).toHaveBeenCalledTimes(1);
  });

  it("图标按钮的按下态（如搜索框展开）用 aria-pressed 表示", () => {
    render(<IconButton icon="search" label="搜索" pressed onPress={vi.fn()} />);
    expect(screen.getByRole("button", { name: "搜索" }).getAttribute("aria-pressed")).toBe("true");
  });

  it("工具条：左侧一行信息、右侧操作，同一行", () => {
    render(<WindowToolbar info="4/140">{<IconButton icon="sort" label="整理" onPress={vi.fn()} />}</WindowToolbar>);
    const bar = screen.getByRole("toolbar");
    expect(bar.textContent).toContain("4/140");
    expect(bar.querySelector(".ui-win-toolbar__info")?.textContent).toBe("4/140");
    expect(bar.querySelector(".ui-win-toolbar__actions button")).not.toBeNull();
  });

  it("格子区：列数与可见行数写进变量，只有这一层滚动", () => {
    render(
      <SlotGrid cols={10} rows={8} label="仓库格子">
        <span>格</span>
      </SlotGrid>,
    );
    const grid = screen.getByRole("group", { name: "仓库格子" });
    expect(grid.style.getPropertyValue("--grid-cols")).toBe("10");
    expect(grid.style.getPropertyValue("--grid-rows")).toBe("8");
    expect(grid.className).toContain("ui-slot-grid");
  });

  it("页签的窗口规格变体带 data-variant=window", () => {
    const { container } = render(<Tabs view="ready" variant="window" tabs={[{ id: "a", label: "境界" }]} activeId="a" onChange={vi.fn()} />);
    expect(container.querySelector(".ui-tabs")?.getAttribute("data-variant")).toBe("window");
  });
});

describe("SegmentFilter（工具条里的分类筛选，窗口规格 3、4）", () => {
  it("一组单选：当前项 aria-checked，点别的报告 ID；不是页签", () => {
    const onChange = vi.fn();
    render(<SegmentFilter label="分类" options={[{ id: "all", label: "全部" }, { id: "eq", label: "装备" }]} active="all" onChange={onChange} />);
    const group = screen.getByRole("radiogroup", { name: "分类" });
    expect(within(group).getByRole("radio", { name: "全部" }).getAttribute("aria-checked")).toBe("true");
    fireEvent.click(within(group).getByRole("radio", { name: "装备" }));
    expect(onChange).toHaveBeenCalledWith("eq");
    expect(screen.queryByRole("tab")).toBeNull();
  });
});
