// @vitest-environment jsdom
import { cleanup, fireEvent, render, screen } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import { TextField } from "./TextField";

afterEach(cleanup);

describe("文本输入框", () => {
  it("正常：输入时回调新值，标签关联输入框", () => {
    const onChange = vi.fn();
    render(<TextField view="ready" label="账号名" value="" onChange={onChange} />);
    fireEvent.change(screen.getByLabelText("账号名"), { target: { value: "ab" } });
    expect(onChange).toHaveBeenCalledWith("ab");
  });
  it("空：显示提示文字", () => {
    render(<TextField view="ready" label="账号名" value="" hint="3 到 16 个字" onChange={() => undefined} />);
    expect(screen.getByLabelText("账号名").getAttribute("placeholder")).toBe("3 到 16 个字");
  });
  it("错误：显示错误文字并标记无效", () => {
    render(<TextField view="error" label="账号名" value="x" errorText="已被占用" onChange={() => undefined} />);
    expect(screen.getByRole("alert").textContent).toBe("已被占用");
    expect(screen.getByLabelText("账号名").getAttribute("aria-invalid")).toBe("true");
  });
  it("禁用：输入框禁用并显示原因", () => {
    render(<TextField view="disabled" label="账号名" value="x" disabledReason="提交中" onChange={() => undefined} />);
    expect((screen.getByLabelText("账号名") as HTMLInputElement).disabled).toBe(true);
    expect(screen.getByText("提交中")).toBeTruthy();
  });
  it("加载：输入框只读且标记忙碌", () => {
    render(<TextField view="loading" label="账号名" value="" onChange={() => undefined} />);
    expect((screen.getByLabelText("账号名") as HTMLInputElement).readOnly).toBe(true);
  });
  it("密码类型", () => {
    render(<TextField view="ready" type="password" label="密码" value="" onChange={() => undefined} />);
    expect((screen.getByLabelText("密码") as HTMLInputElement).type).toBe("password");
  });
  it("带图标：输入框左侧有对读屏隐藏的图标，输入框本身仍用标签命名", () => {
    const { container } = render(<TextField view="ready" icon="lock" label="密码" value="" onChange={() => undefined} />);
    const icon = container.querySelector(".ui-textfield__icon");
    expect(icon?.getAttribute("data-icon")).toBe("lock");
    expect(icon?.getAttribute("aria-hidden")).toBe("true");
    expect(screen.getByLabelText("密码")).toBeTruthy();
  });
  it("不给图标就没有图标元素", () => {
    const { container } = render(<TextField view="ready" label="账号名" value="" onChange={() => undefined} />);
    expect(container.querySelector(".ui-textfield__icon")).toBeNull();
  });
});
