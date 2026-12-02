// @vitest-environment jsdom
import { cleanup, fireEvent, render, screen } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import { Checkbox } from "./Checkbox";

afterEach(cleanup);

describe("勾选框", () => {
  it("显示文案；点击或点文字都回调新值", () => {
    const onChange = vi.fn();
    render(<Checkbox label="记住账号" checked={false} onChange={onChange} />);
    const box = screen.getByRole("checkbox", { name: "记住账号" });
    expect(box.getAttribute("aria-checked")).toBe("false");
    fireEvent.click(box);
    expect(onChange).toHaveBeenLastCalledWith(true);
    fireEvent.click(screen.getByText("记住账号"));
    expect(onChange).toHaveBeenCalledTimes(2);
  });

  it("已勾选状态；空格键切换", () => {
    const onChange = vi.fn();
    render(<Checkbox label="同意协议" checked onChange={onChange} />);
    const box = screen.getByRole("checkbox");
    expect(box.getAttribute("aria-checked")).toBe("true");
    fireEvent.keyDown(box, { key: " " });
    expect(onChange).toHaveBeenCalledWith(false);
  });

  it("禁用：不回调，并说明原因", () => {
    const onChange = vi.fn();
    render(<Checkbox label="记住账号" checked={false} onChange={onChange} disabledReason="提交中" />);
    const box = screen.getByRole("checkbox");
    expect(box.getAttribute("aria-disabled")).toBe("true");
    fireEvent.click(box);
    expect(onChange).not.toHaveBeenCalled();
    expect(screen.getByText("提交中")).toBeTruthy();
  });

  it("错误：显示原因并标记无效", () => {
    render(<Checkbox label="同意协议" checked={false} onChange={vi.fn()} errorText="请先勾选" />);
    expect(screen.getByRole("alert").textContent).toBe("请先勾选");
    expect(screen.getByRole("checkbox").getAttribute("aria-invalid")).toBe("true");
  });
});
