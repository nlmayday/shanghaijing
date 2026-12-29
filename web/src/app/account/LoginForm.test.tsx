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
  agreement: { phase: "ready", version: 1, documentKey: "loc.agreement.v1.body" },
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
    expect(onSubmit).toHaveBeenCalledWith({ mode: "login", accountName: "alice", password: PW, requestId: "r-1", remember: false });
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
  it("登录页不显示开发态的“实名资格／开发环境已跳过”，开发构建也不显示（界面盘点 2026-12-25，总指挥裁定）", () => {
    show({});
    expect(screen.queryByText("开发环境已跳过")).toBeNull();
    expect(screen.queryByText("实名资格")).toBeNull();
  });

  it("口令输入框是密码类型", () => {
    show({});
    expect((screen.getByLabelText(t("loc.ui.login.password")) as HTMLInputElement).type).toBe("password");
  });

  // UI 逐屏第 4 条（总指挥 2026-12-30）：确认密码框原来没有锁图标、没有占位字，和上面两个框不一致。
  it("注册：确认密码框与密码框同样带锁图标和占位字", () => {
    show({ mode: "register" });
    const field = screen.getByLabelText(t("loc.ui.login.confirm_password")) as HTMLInputElement;
    expect(field.placeholder).toBe(t("loc.ui.login.confirm_hint"));
    expect(field.closest(".ui-textfield")?.querySelector("[data-icon='lock'], .ui-textfield__icon")).not.toBeNull();
  });

  it("注册：两次口令不一致属格式类，输入时不报，离开确认框才在字段下提示；提交仍禁用", () => {
    show({ mode: "register", initial: { accountName: "alice", password: PW } });
    const field = screen.getByLabelText(t("loc.ui.login.confirm_password"));
    fireEvent.change(field, { target: { value: "other" } });
    expect(document.querySelectorAll('.ui-textfield[data-view="error"]').length).toBe(0);
    fireEvent.blur(field);
    expect(document.querySelectorAll('.ui-textfield[data-view="error"]').length).toBe(1);
    expect(screen.getByText(t("loc.ui.login.password_mismatch"))).toBeTruthy();
    expect(screen.getByRole("button", { name: t("loc.ui.login.submit_register") }).getAttribute("aria-disabled")).toBe("true");
  });

  it("登录页有“注册新账号”入口，点击通知上层；注册页有“返回登录”", () => {
    const onModeChange = vi.fn();
    show({ onModeChange });
    fireEvent.click(screen.getByRole("button", { name: t("loc.ui.login.to_register") }));
    expect(onModeChange).toHaveBeenCalledWith("register");
    cleanup();
    show({ onModeChange, mode: "register" });
    fireEvent.click(screen.getByRole("button", { name: t("loc.ui.login.to_login") }));
    expect(onModeChange).toHaveBeenCalledWith("login");
  });
});

describe("登录页新增内容", () => {
  it("主按钮标出 Enter 快捷键；在输入框里按 Enter 等同点击", () => {
    const onSubmit = vi.fn();
    show({ onSubmit, initial: { accountName: "alice", password: PW } });
    expect(submitButton().querySelector(".ui-button__key")?.textContent).toBe("Enter");
    expect(submitButton().className).toContain("ui-button--hero");
    fireEvent.keyDown(screen.getByLabelText(t("loc.ui.login.password")), { key: "Enter" });
    expect(onSubmit).toHaveBeenCalledTimes(1);
  });

  it("记住账号：按初值勾选，提交时带上勾选状态", () => {
    const onSubmit = vi.fn();
    show({ onSubmit, initial: { accountName: "alice", password: PW, remember: true } });
    const box = screen.getByRole("checkbox", { name: t("loc.ui.login.remember") });
    expect(box.getAttribute("aria-checked")).toBe("true");
    fireEvent.click(box);
    fireEvent.click(submitButton());
    expect(onSubmit).toHaveBeenCalledWith(expect.objectContaining({ remember: false }));
  });

  it("注册页没有记住账号", () => {
    show({ mode: "register" });
    expect(screen.queryByRole("checkbox", { name: t("loc.ui.login.remember") })).toBeNull();
  });
});

describe("注册页协议与逐项校验", () => {
  const registerButton = (): HTMLElement => screen.getByRole("button", { name: t("loc.ui.login.submit_register") });
  const agreeBox = (): HTMLElement => screen.getByRole("checkbox", { name: t("loc.ui.login.agree") });
  const filled = { accountName: "alice", password: PW };
  const ready3 = { phase: "ready", version: 3, documentKey: "loc.agreement.v1.body" } as const;
  const confirm = (): void => void fireEvent.change(screen.getByLabelText(t("loc.ui.login.confirm_password")), { target: { value: PW } });

  it("未勾选时创建账号禁用并说明；显示服务端给的协议版本", () => {
    show({ mode: "register", agreement: ready3, initial: filled });
    confirm();
    expect(agreeBox().getAttribute("aria-checked")).toBe("false");
    expect(registerButton().getAttribute("aria-disabled")).toBe("true");
    expect(screen.getByText(t("loc.ui.login.need_agree"))).toBeTruthy();
    expect(screen.getByText(t("loc.ui.login.agreement_version", { version: "3" }))).toBeTruthy();
  });

  it("勾选后可提交，并带上服务端给的协议版本号（数字）", () => {
    const onSubmit = vi.fn();
    show({ mode: "register", agreement: ready3, initial: filled, onSubmit });
    confirm();
    fireEvent.click(agreeBox());
    fireEvent.click(registerButton());
    expect(onSubmit).toHaveBeenCalledWith(expect.objectContaining({ mode: "register", agreementVersion: 3 }));
  });

  // 总指挥 2026-12-26：协议名可以点开看正文；正文取协议接口给的文案键。
  it("点《用户协议》展开正文，再点收起；勾选状态不变", () => {
    show({ mode: "register", agreement: ready3, initial: filled });
    const link = screen.getByRole("button", { name: t("loc.ui.login.agreement_link") });
    expect(link.getAttribute("aria-expanded")).toBe("false");
    fireEvent.click(link);
    expect(link.getAttribute("aria-expanded")).toBe("true");
    expect(screen.getByTestId("acct-agreement-body").textContent).toBe(t("loc.agreement.v1.body"));
    expect(agreeBox().getAttribute("aria-checked")).toBe("false");
    fireEvent.click(link);
    expect(screen.queryByTestId("acct-agreement-body")).toBeNull();
  });

  it("协议还在取：创建账号禁用并说明", () => {
    show({ mode: "register", agreement: { phase: "loading" }, initial: filled });
    confirm();
    fireEvent.click(agreeBox());
    expect(registerButton().getAttribute("aria-disabled")).toBe("true");
    expect(screen.getByText(t("loc.ui.login.agreement_loading"))).toBeTruthy();
  });

  it("协议取不到：创建账号禁用，给重试", () => {
    const onAgreementRetry = vi.fn();
    show({ mode: "register", agreement: { phase: "error" }, initial: filled, onAgreementRetry });
    confirm();
    fireEvent.click(agreeBox());
    expect(registerButton().getAttribute("aria-disabled")).toBe("true");
    expect(screen.getByText(t("loc.ui.login.agreement_error"))).toBeTruthy();
    fireEvent.click(screen.getByRole("button", { name: t("loc.ui.login.agreement_retry") }));
    expect(onAgreementRetry).toHaveBeenCalledTimes(1);
  });

  it("必填类：离开输入框时为空不提示；点过提交后才在字段下提示，填写后消失", () => {
    show({ mode: "register" });
    const field = screen.getByLabelText(t("loc.ui.login.account"));
    fireEvent.blur(field);
    expect(screen.queryByText(t("loc.ui.login.account_need"))).toBeNull();
    fireEvent.click(screen.getByRole("button", { name: t("loc.ui.login.submit_register") }));
    expect(screen.getByText(t("loc.ui.login.account_need"))).toBeTruthy();
    fireEvent.change(field, { target: { value: "alice" } });
    expect(screen.queryByText(t("loc.ui.login.account_need"))).toBeNull();
  });

  it("刚打开不显示任何校验提示；点过“进入游戏”后，空字段都显示", () => {
    show({ mode: "register" });
    expect(screen.queryByText(t("loc.ui.login.account_need"))).toBeNull();
    expect(screen.queryByText(t("loc.ui.login.password_need"))).toBeNull();
    fireEvent.click(screen.getByRole("button", { name: t("loc.ui.login.submit_register") }));
    expect(screen.getByText(t("loc.ui.login.account_need"))).toBeTruthy();
    expect(screen.getByText(t("loc.ui.login.password_need"))).toBeTruthy();
    expect(screen.getByText(t("loc.ui.login.confirm_need"))).toBeTruthy();
  });
});
