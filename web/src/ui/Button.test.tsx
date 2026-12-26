// @vitest-environment jsdom
import { cleanup, fireEvent, render, screen } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import { sequentialRequestIds } from "../net/request-id";
import { Button, type ButtonProps } from "./Button";
import { RequestIdProvider } from "./request-context";

afterEach(cleanup);

function renderButton(props: ButtonProps) {
  const ids = sequentialRequestIds("r");
  const ui = (p: ButtonProps) => (
    <RequestIdProvider value={ids}>
      <Button {...p} />
    </RequestIdProvider>
  );
  const view = render(ui(props));
  return { ...view, update: (p: ButtonProps) => view.rerender(ui(p)), button: () => screen.getByRole("button") };
}

describe("按钮五态", () => {
  it("可执行：点击触发一次回调并带请求 ID", () => {
    const onPress = vi.fn();
    const { button } = renderButton({ label: "购买", state: "idle", onPress });
    fireEvent.click(button());
    expect(onPress).toHaveBeenCalledTimes(1);
    expect(onPress).toHaveBeenCalledWith("r-1");
    expect(button().dataset["state"]).toBe("idle");
  });

  it("进行中：显示等待并声明忙碌，连续点击只触发一次回调，请求 ID 不变", () => {
    const onPress = vi.fn();
    const { button, update } = renderButton({ label: "购买", state: "idle", onPress });
    fireEvent.click(button());
    fireEvent.click(button()); // 父组件还没来得及切到 pending
    update({ label: "购买", state: "pending", onPress });
    fireEvent.click(button());
    fireEvent.click(button());
    expect(onPress).toHaveBeenCalledTimes(1);
    expect(button().getAttribute("aria-busy")).toBe("true");
    expect(button().dataset["requestId"]).toBe("r-1");
  });

  it("错误：显示原因，重试沿用同一个请求 ID（服务端按幂等返回原结果）", () => {
    const onPress = vi.fn();
    const { button, update } = renderButton({ label: "购买", state: "idle", onPress });
    fireEvent.click(button());
    update({ label: "购买", state: "pending", onPress });
    update({ label: "购买", state: "error", errorText: "超时，正在查询结果", onPress });
    expect(screen.getByText("超时，正在查询结果")).toBeTruthy();
    fireEvent.click(button());
    expect(onPress).toHaveBeenNthCalledWith(2, "r-1");
  });

  it("成功：显示结果，下一次操作换新的请求 ID", () => {
    const onPress = vi.fn();
    const { button, update } = renderButton({ label: "购买", state: "idle", onPress });
    fireEvent.click(button());
    update({ label: "购买", state: "pending", onPress });
    update({ label: "购买", state: "success", onPress });
    expect(button().dataset["state"]).toBe("success");
    update({ label: "购买", state: "idle", onPress });
    fireEvent.click(button());
    expect(onPress).toHaveBeenNthCalledWith(2, "r-2");
  });

  it("禁用：显示原因文字，不发送请求", () => {
    const onPress = vi.fn();
    const { button } = renderButton({ label: "购买", state: "disabled", disabledReason: "灵石不足", onPress });
    fireEvent.click(button());
    expect(onPress).not.toHaveBeenCalled();
    expect(screen.getByText("灵石不足")).toBeTruthy();
    expect(button().getAttribute("aria-disabled")).toBe("true");
  });

  it("待填写（可预期的未就绪，例如还没填完、还没选角色）：仍是禁用、提示在按钮下方，但标为 awaiting（保持外形、只降亮度）", () => {
    const onPress = vi.fn();
    const { button } = renderButton({ label: "进入游戏", state: "disabled", disabledReason: "请先填写账号名和密码", awaiting: true, size: "hero", onPress });
    fireEvent.click(button());
    expect(onPress).not.toHaveBeenCalled();
    expect(button().getAttribute("aria-disabled")).toBe("true");
    expect(button().dataset["awaiting"]).toBe("true");
    expect(screen.getByText("请先填写账号名和密码")).toBeTruthy();
  });

  it("真正不可用（维护、版本不符、服务端拒绝）不标 awaiting，用参考单的禁用样式", () => {
    const { button } = renderButton({ label: "进入游戏", state: "disabled", disabledReason: "服务器维护中", size: "hero", onPress: vi.fn() });
    expect(button().dataset["awaiting"]).toBeUndefined();
  });

  it("禁用状态没有原因时类型检查不过", () => {
    const onPress = vi.fn();
    // @ts-expect-error disabled 必须带 disabledReason
    const props: ButtonProps = { label: "购买", state: "disabled", onPress };
    expect(props.state).toBe("disabled");
  });
});

describe("主按钮（hero 尺寸与快捷键标注）", () => {
  it("hero 尺寸加专属样式类；按钮名称仍只是文案，快捷键标在按钮内且对读屏隐藏", () => {
    const { button } = renderButton({ label: "进入游戏", state: "idle", size: "hero", hotkey: "Enter", onPress: vi.fn() });
    expect(button().className).toContain("ui-button--hero");
    expect(screen.getByRole("button", { name: "进入游戏" })).toBe(button());
    const key = button().querySelector(".ui-button__key");
    expect(key?.textContent).toBe("Enter");
    expect(key?.getAttribute("aria-hidden")).toBe("true");
  });

  it("不给快捷键就没有标注", () => {
    const { button } = renderButton({ label: "购买", state: "idle", onPress: vi.fn() });
    expect(button().querySelector(".ui-button__key")).toBeNull();
  });
});

describe("尺寸", () => {
  it("small：窗口内的小按钮（与工具条图标按钮同高，窗口规格 4）", () => {
    const { button } = renderButton({ label: "切换", state: "idle", size: "small", onPress: vi.fn() });
    expect(button().classList.contains("ui-button--small")).toBe(true);
  });
});

// 本地操作（打开确认框、编辑布局的放大缩小、预设）不等服务端结果：每次按都触发，不按“等待结果”上锁（总指挥 2026-12-26 改 HUD 布局时补）。
describe("本地操作按钮", () => {
  it("local：连续按每次都触发，状态一直是 idle", () => {
    const onPress = vi.fn();
    const { button } = renderButton({ label: "放大", state: "idle", local: true, onPress });
    fireEvent.click(button());
    fireEvent.click(button());
    fireEvent.click(button());
    expect(onPress).toHaveBeenCalledTimes(3);
  });

  it("local 但禁用：不触发", () => {
    const onPress = vi.fn();
    const { button } = renderButton({ label: "放大", state: "disabled", disabledReason: "放不下", local: true, onPress });
    fireEvent.click(button());
    expect(onPress).not.toHaveBeenCalled();
  });
});
