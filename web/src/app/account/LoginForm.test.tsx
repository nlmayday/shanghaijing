// @vitest-environment jsdom
import { cleanup, fireEvent, render, screen } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import { ErrorCode } from "../../gen/shj/v1/errors_pb";
import { t } from "../../i18n";
import { RequestIdProvider } from "../../ui";
import { sequentialRequestIds } from "../../net/request-id";
import { makeAccountError } from "../../state/account";
import { LoginForm, type LoginFormProps } from "./LoginForm";

afterEach(cleanup);

const PW = "pw-const";
const base: LoginFormProps = {
  view: "form",
  mode: "login",
  onModeChange: () => undefined,
  pending: false,
  error: null,
  blockedReason: null,
  onSubmit: () => undefined,
};

const show = (props: Partial<LoginFormProps>) =>
  render(
    <RequestIdProvider value={sequentialRequestIds("r")}>
      <LoginForm {...base} {...props} />
    </RequestIdProvider>,
  );

const submitButton = (): HTMLElement => screen.getByRole("button", { name: t("loc.ui.login.submit_login") });

describe("登录页五种状态", () => {
  it("加载：只显示加载提示，没有输入框", () => {
    show({ view: "loading" });
    expect(screen.getByRole("status").textContent).toContain(t("loc.ui.common.loading"));
    expect(screen.queryByLabelText(t("loc.ui.login.account"))).toBeNull();
  });

  it("空：输入框为空，提交按钮禁用并说明原因", () => {
    show({});
    expect((screen.getByLabelText(t("loc.ui.login.account")) as HTMLInputElement).value).toBe("");
    expect(submitButton().getAttribute("aria-disabled")).toBe("true");
    expect(screen.getByText(t("loc.ui.login.need_fields"))).toBeTruthy();
  });

  it("正常：填好后点提交，带着输入内容与请求 ID 回调", () => {
    const onSubmit = vi.fn();
    show({ onSubmit, initial: { accountName: "alice", password: PW } });
    expect(submitButton().getAttribute("aria-disabled")).toBe("false");
    fireEvent.click(submitButton());
    expect(onSubmit).toHaveBeenCalledWith({ mode: "login", accountName: "alice", password: PW, requestId: "r-1" });
  });

  it("错误：显示该错误码的独立文案", () => {
    const error = makeAccountError(ErrorCode.AUTH_INVALID_CREDENTIALS, [], false);
    show({ initial: { accountName: "alice", password: PW }, error });
    expect(screen.getByRole("alert").textContent).toContain(t("loc.err.auth_invalid_credentials"));
  });

  it("禁用：整体不可提交，显示原因，点击不回调", () => {
    const onSubmit = vi.fn();
    show({ onSubmit, initial: { accountName: "alice", password: PW }, blockedReason: t("loc.err.maintenance") });
    expect(screen.getByText(t("loc.err.maintenance"))).toBeTruthy();
    fireEvent.click(submitButton());
    expect(onSubmit).not.toHaveBeenCalled();
  });

  it("提交中：按钮忙碌，重复点击不再回调", () => {
    const onSubmit = vi.fn();
    show({ onSubmit, pending: true, initial: { accountName: "alice", password: PW } });
    expect(submitButton().getAttribute("aria-busy")).toBe("true");
    fireEvent.click(submitButton());
    expect(onSubmit).not.toHaveBeenCalled();
  });
});

describe("登录页其他内容", () => {
  it("实名资格一栏显示“开发环境已跳过”", () => {
    show({});
    expect(screen.getByText(t("loc.ui.login.real_name_skipped"))).toBeTruthy();
  });

  it("口令输入框是密码类型", () => {
    show({});
    expect((screen.getByLabelText(t("loc.ui.login.password")) as HTMLInputElement).type).toBe("password");
  });

  it("注册：两次口令不一致时禁用提交并说明", () => {
    show({ mode: "register", initial: { accountName: "alice", password: PW } });
    fireEvent.change(screen.getByLabelText(t("loc.ui.login.confirm_password")), { target: { value: "other" } });
    expect(screen.getByText(t("loc.ui.login.password_mismatch"))).toBeTruthy();
    expect(screen.getByRole("button", { name: t("loc.ui.login.submit_register") }).getAttribute("aria-disabled")).toBe("true");
  });

  it("切换标签通知上层", () => {
    const onModeChange = vi.fn();
    show({ onModeChange });
    fireEvent.click(screen.getByRole("tab", { name: t("loc.ui.login.tab_register") }));
    expect(onModeChange).toHaveBeenCalledWith("register");
  });
});
