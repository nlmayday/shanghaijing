// @vitest-environment jsdom
import { cleanup, fireEvent, render, screen } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import { sequentialRequestIds } from "../net/request-id";
import { ConfirmDialog } from "./ConfirmDialog";
import { RequestIdProvider } from "./request-context";

afterEach(cleanup);

const withIds = (node: JSX.Element) => <RequestIdProvider value={sequentialRequestIds("f")}>{node}</RequestIdProvider>;

const facts = { object: "回春散", quantity: "×20", cost: "灵石 1,200", result: "获得 20 个回春散" };

describe("确认框：对象、数量、费用、结果（P2-C02）", () => {
  it("四项按定义列表显示", () => {
    render(withIds(<ConfirmDialog title="购买" facts={facts} state="idle" onConfirm={() => undefined} onCancel={() => undefined}>{null}</ConfirmDialog>));
    const terms = screen.getAllByRole("term").map((n) => n.textContent);
    expect(terms).toEqual(["对象", "数量", "费用", "结果"]);
    const defs = screen.getAllByRole("definition").map((n) => n.textContent);
    expect(defs).toEqual(["回春散", "×20", "灵石 1,200", "获得 20 个回春散"]);
  });

  it("没有数量与费用时只列对象与结果", () => {
    render(
      withIds(
        <ConfirmDialog title="分解" facts={{ object: "玄铁剑", result: "物品消失，材料以服务端结果为准" }} state="idle" onConfirm={() => undefined} onCancel={() => undefined}>
          {null}
        </ConfirmDialog>,
      ),
    );
    expect(screen.getAllByRole("term").map((n) => n.textContent)).toEqual(["对象", "结果"]);
  });

  it("Esc 只取消、从不确认；进行中确认按钮重复点击不再发出", () => {
    const onConfirm = vi.fn();
    const onCancel = vi.fn();
    const { rerender } = render(withIds(<ConfirmDialog title="购买" facts={facts} state="idle" onConfirm={onConfirm} onCancel={onCancel}>{null}</ConfirmDialog>));
    fireEvent.keyDown(screen.getByRole("dialog"), { key: "Escape" });
    fireEvent.keyDown(screen.getByRole("dialog"), { key: "Enter" });
    expect(onConfirm).not.toHaveBeenCalled();
    expect(onCancel).toHaveBeenCalledTimes(1);
    rerender(withIds(<ConfirmDialog title="购买" facts={facts} state="pending" onConfirm={onConfirm} onCancel={onCancel}>{null}</ConfirmDialog>));
    const confirm = screen.getByRole("button", { name: /确认/u });
    for (let i = 0; i < 5; i += 1) fireEvent.click(confirm);
    fireEvent.keyDown(screen.getByRole("dialog"), { key: "Escape" });
    expect(onConfirm).not.toHaveBeenCalled();
    expect(onCancel).toHaveBeenCalledTimes(1);
  });
});
