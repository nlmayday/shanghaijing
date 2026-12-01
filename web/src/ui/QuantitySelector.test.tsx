// @vitest-environment jsdom
import { cleanup, fireEvent, render, screen } from "@testing-library/react";
import { useState, type ReactElement } from "react";
import { afterEach, describe, expect, it, vi } from "vitest";
import { QuantitySelector } from "./QuantitySelector";

afterEach(cleanup);

function Host({ onChange }: { readonly onChange?: (n: number) => void }): ReactElement {
  const [value, setValue] = useState(1);
  return (
    <QuantitySelector
      view="ready"
      label="数量"
      value={value}
      min={1}
      max={20}
      maxReason="背包剩余 20 格"
      onChange={(n) => {
        onChange?.(n);
        setValue(n);
      }}
    />
  );
}

const input = (): HTMLInputElement => screen.getByRole("textbox", { name: "数量" }) as HTMLInputElement;

describe("数量选择器（P2-C02）", () => {
  it("加减按钮在 [min, max] 内移动，到边界不再越过", () => {
    const onChange = vi.fn();
    render(<Host onChange={onChange} />);
    fireEvent.click(screen.getByRole("button", { name: "减少" }));
    expect(input().value).toBe("1");
    fireEvent.click(screen.getByRole("button", { name: "增加" }));
    expect(input().value).toBe("2");
    expect(onChange).toHaveBeenLastCalledWith(2);
  });

  it("“最大”直接取上限，并显示上限原因", () => {
    render(<Host />);
    expect(screen.queryByText("背包剩余 20 格")).toBeNull();
    fireEvent.click(screen.getByRole("button", { name: "最大" }));
    expect(input().value).toBe("20");
    expect(screen.getByText("背包剩余 20 格")).toBeTruthy();
    expect(screen.getByRole("button", { name: "增加" }).getAttribute("aria-disabled")).toBe("true");
  });

  it("输入超过上限按上限算并说明原因；低于下限按下限算；非数字不改值", () => {
    const onChange = vi.fn();
    render(<Host onChange={onChange} />);
    fireEvent.change(input(), { target: { value: "999" } });
    expect(onChange).toHaveBeenLastCalledWith(20);
    expect(input().value).toBe("20");
    expect(screen.getByText("背包剩余 20 格")).toBeTruthy();
    fireEvent.change(input(), { target: { value: "0" } });
    expect(onChange).toHaveBeenLastCalledWith(1);
    onChange.mockClear();
    fireEvent.change(input(), { target: { value: "abc" } });
    expect(onChange).not.toHaveBeenCalled();
  });

  it("禁用时显示原因，按钮与输入都不改值", () => {
    const onChange = vi.fn();
    render(<QuantitySelector view="disabled" disabledReason="物品已锁定" label="数量" value={3} min={1} max={9} maxReason="x" onChange={onChange} />);
    expect(screen.getByText("物品已锁定")).toBeTruthy();
    fireEvent.click(screen.getByRole("button", { name: "增加" }));
    fireEvent.click(screen.getByRole("button", { name: "最大" }));
    expect(input().disabled).toBe(true);
    expect(onChange).not.toHaveBeenCalled();
  });
});
