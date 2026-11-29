// @vitest-environment jsdom
import { cleanup, fireEvent, render, screen } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import { ErrorCode } from "../../../gen/shj/v1/common_pb";
import { t } from "../../../i18n";
import { makeAccountError } from "../../../state/account";
import { TakeoverDialog, type TakeoverDialogProps } from "./TakeoverDialog";

afterEach(cleanup);

function show(over: Partial<TakeoverDialogProps> = {}) {
  const props: TakeoverDialogProps = { pending: false, error: null, onConfirm: vi.fn(), onCancel: vi.fn(), ...over };
  const view = render(<TakeoverDialog {...props} />);
  return { props, view };
}

describe("UI-ACC-004 顶号确认框", () => {
  it("说明旧设备仍在线，给出确认与取消", () => {
    show();
    expect(screen.getByRole("dialog", { name: t("loc.ui.takeover.title") })).toBeTruthy();
    expect(screen.getByText(t("loc.ui.takeover.body"))).toBeTruthy();
  });

  it("确认路径", () => {
    const { props } = show();
    fireEvent.click(screen.getByRole("button", { name: t("loc.ui.takeover.confirm") }));
    expect(props.onConfirm).toHaveBeenCalledTimes(1);
    expect(props.onCancel).not.toHaveBeenCalled();
  });

  it("取消路径", () => {
    const { props } = show();
    fireEvent.click(screen.getByRole("button", { name: t("loc.ui.common.cancel") }));
    expect(props.onCancel).toHaveBeenCalledTimes(1);
    expect(props.onConfirm).not.toHaveBeenCalled();
  });

  it("确认后等待期间：确认按钮进行中、不可重复点击，取消也不生效", () => {
    const { props } = show({ pending: true });
    const confirm = screen.getByRole("button", { name: t("loc.ui.takeover.confirm") });
    expect(confirm.getAttribute("aria-busy")).toBe("true");
    fireEvent.click(confirm);
    fireEvent.click(screen.getByRole("button", { name: t("loc.ui.common.cancel") }));
    expect(props.onConfirm).not.toHaveBeenCalled();
    expect(props.onCancel).not.toHaveBeenCalled();
  });

  it("失败：显示对应文案，仍可再次确认", () => {
    const { props } = show({ error: makeAccountError(ErrorCode.UNAVAILABLE, [], true) });
    expect(screen.getByText(t("loc.err.unavailable"))).toBeTruthy();
    fireEvent.click(screen.getByRole("button", { name: t("loc.ui.takeover.confirm") }));
    expect(props.onConfirm).toHaveBeenCalledTimes(1);
  });
});
