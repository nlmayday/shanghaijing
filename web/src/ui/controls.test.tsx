// @vitest-environment jsdom
import { cleanup, fireEvent, render, screen, within } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import { sequentialRequestIds } from "../net/request-id";
import { ConfirmDialog } from "./ConfirmDialog";
import { ItemSlot } from "./ItemSlot";
import { Panel } from "./Panel";
import { ProgressBar } from "./ProgressBar";
import { RequestIdProvider } from "./request-context";
import { Tabs } from "./Tabs";
import { Toast } from "./Toast";

afterEach(cleanup);

const withIds = (node: JSX.Element) => <RequestIdProvider value={sequentialRequestIds("c")}>{node}</RequestIdProvider>;

describe("确认框", () => {
  it("勾选项默认不选中，全部勾上前不能确认", () => {
    const onConfirm = vi.fn();
    render(
      withIds(
        <ConfirmDialog
          title="进入青丘月窟"
          acknowledgements={["我已看到本次可能损失的实例", "我知道死亡后退出至区域营地"]}
          state="idle"
          onConfirm={onConfirm}
          onCancel={() => undefined}
        >
          <p>风险说明</p>
        </ConfirmDialog>,
      ),
    );
    const boxes = screen.getAllByRole("checkbox") as HTMLInputElement[];
    expect(boxes).toHaveLength(2);
    expect(boxes.every((b) => !b.checked)).toBe(true);
    const confirm = screen.getByRole("button", { name: /确认/u });
    fireEvent.click(confirm);
    expect(onConfirm).not.toHaveBeenCalled();
    fireEvent.click(boxes[0] as HTMLInputElement);
    fireEvent.click(confirm);
    expect(onConfirm).not.toHaveBeenCalled();
    fireEvent.click(boxes[1] as HTMLInputElement);
    fireEvent.click(confirm);
    expect(onConfirm).toHaveBeenCalledWith("c-1");
  });

  it("高价值确认：输入名称不匹配不能提交，匹配后可以", () => {
    const onConfirm = vi.fn();
    render(
      withIds(
        <ConfirmDialog title="分解" confirmPhrase="玄铁剑" state="idle" onConfirm={onConfirm} onCancel={() => undefined}>
          <p>不可逆</p>
        </ConfirmDialog>,
      ),
    );
    const input = screen.getByRole("textbox");
    const confirm = screen.getByRole("button", { name: /确认/u });
    fireEvent.change(input, { target: { value: "玄铁" } });
    fireEvent.click(confirm);
    expect(onConfirm).not.toHaveBeenCalled();
    expect(confirm.getAttribute("aria-disabled")).toBe("true");
    fireEvent.change(input, { target: { value: "玄铁剑" } });
    fireEvent.click(confirm);
    expect(onConfirm).toHaveBeenCalledTimes(1);
  });

  it("取消与 Esc 都走取消；进行中时不能关闭", () => {
    const onCancel = vi.fn();
    const { rerender } = render(
      withIds(
        <ConfirmDialog title="t" state="idle" onConfirm={() => undefined} onCancel={onCancel}>
          <p>x</p>
        </ConfirmDialog>,
      ),
    );
    fireEvent.click(screen.getByRole("button", { name: /取消/u }));
    fireEvent.keyDown(screen.getByRole("dialog"), { key: "Escape" });
    expect(onCancel).toHaveBeenCalledTimes(2);
    rerender(
      withIds(
        <ConfirmDialog title="t" state="pending" onConfirm={() => undefined} onCancel={onCancel}>
          <p>x</p>
        </ConfirmDialog>,
      ),
    );
    fireEvent.keyDown(screen.getByRole("dialog"), { key: "Escape" });
    fireEvent.click(screen.getByRole("button", { name: /取消/u }));
    expect(onCancel).toHaveBeenCalledTimes(2);
  });
});

describe("物品格", () => {
  it("品阶同时用颜色和形状标识，并有文字", () => {
    render(<ItemSlot view="ready" item={{ name: "玄铁剑", quality: "bao" }} />);
    const slot = screen.getByRole("button");
    expect(slot.dataset["quality"]).toBe("bao");
    const mark = slot.querySelector("[data-mark='quality']") as HTMLElement;
    expect(mark).toBeTruthy();
    expect(mark.style.getPropertyValue("--mark-shape")).toBe("var(--q-bao-mark)");
    expect(slot.style.getPropertyValue("--slot-color")).toBe("var(--q-bao)");
    expect(slot.getAttribute("aria-label")).toMatch(/宝品/u);
  });

  it("凡品不画形状标记（默认档，边框色已够）；灵品以上照画（总指挥 2026-12-16）", () => {
    render(<ItemSlot view="ready" item={{ name: "铁剑", quality: "fan" }} />);
    expect(screen.getByRole("button").querySelector("[data-mark='quality']")).toBeNull();
    expect(screen.getByRole("button").getAttribute("aria-label")).toMatch(/凡品/u);
    cleanup();
    render(<ItemSlot view="ready" item={{ name: "青锋", quality: "ling" }} />);
    expect(screen.getByRole("button").querySelector("[data-mark='quality']")).not.toBeNull();
  });

  it("空格", () => {
    render(<ItemSlot view="empty" />);
    expect(screen.getByRole("button").dataset["state"]).toBe("empty");
  });

  it("锁定、绑定角标与数量", () => {
    render(<ItemSlot view="ready" item={{ name: "灵石袋", quality: "fan", bound: true, locked: true, count: 12 }} />);
    const slot = screen.getByRole("button");
    expect(within(slot).getByText("绑")).toBeTruthy();
    expect(slot.querySelector("[data-badge='locked']")).toBeTruthy();
    expect(within(slot).getByText("12")).toBeTruthy();
  });

  it("禁用必须有原因并显示", () => {
    render(<ItemSlot view="disabled" disabledReason="挂单中" />);
    expect(screen.getByRole("button").getAttribute("title")).toBe("挂单中");
  });
});

describe("其余控件的状态", () => {
  it("面板五态", () => {
    const { rerender } = render(<Panel title="背包" view="loading" />);
    expect(screen.getByRole("status")).toBeTruthy();
    rerender(<Panel title="背包" view="empty" emptyText="还没有物品" />);
    expect(screen.getByText("还没有物品")).toBeTruthy();
    rerender(
      <Panel title="背包" view="ready">
        <p>内容</p>
      </Panel>,
    );
    expect(screen.getByText("内容")).toBeTruthy();
    const onRetry = vi.fn();
    rerender(<Panel title="背包" view="error" errorText="读取失败" onRetry={onRetry} />);
    fireEvent.click(screen.getByRole("button", { name: /重试/u }));
    expect(onRetry).toHaveBeenCalled();
    rerender(<Panel title="背包" view="disabled" disabledReason="战斗中不可打开" />);
    expect(screen.getByText("战斗中不可打开")).toBeTruthy();
  });

  it("标签页：标了红点的标签带红点标记（04_ux/02 §8，如可提交任务）", () => {
    render(
      <Tabs view="ready" tabs={[{ id: "a", label: "主线" }, { id: "b", label: "支线", dot: true }]} activeId="a" onChange={vi.fn()}>
        <p>页</p>
      </Tabs>,
    );
    const [a, b] = screen.getAllByRole("tab");
    expect(a?.querySelector("[data-red-dot]")).toBeNull();
    expect(b?.querySelector("[data-red-dot]")).not.toBeNull();
    expect(b?.textContent).toBe("支线");
  });

  it("标签页：禁用的标签显示原因，不能切换", () => {
    const onChange = vi.fn();
    render(
      <Tabs
        view="ready"
        tabs={[
          { id: "a", label: "装备" },
          { id: "b", label: "兽魂", disabledReason: "未解锁" },
        ]}
        activeId="a"
        onChange={onChange}
      >
        <p>页</p>
      </Tabs>,
    );
    const tabs = screen.getAllByRole("tab");
    fireEvent.click(tabs[1] as HTMLElement);
    expect(onChange).not.toHaveBeenCalled();
    expect(tabs[1]?.getAttribute("title")).toBe("未解锁");
    expect(tabs[0]?.getAttribute("aria-selected")).toBe("true");
  });

  it("进度条：数值与无障碍属性", () => {
    render(<ProgressBar view="ready" label="修为" value={30} max={120} />);
    const bar = screen.getByRole("progressbar");
    expect(bar.getAttribute("aria-valuenow")).toBe("30");
    expect(bar.getAttribute("aria-valuemax")).toBe("120");
  });

  it("提示：类型同时有形状标识与文字", () => {
    render(<Toast kind="error" text="购买未完成" />);
    const toast = screen.getByRole("alert");
    expect(toast.querySelector("[data-mark]")).toBeTruthy();
    expect(screen.getByText("购买未完成")).toBeTruthy();
  });
});
