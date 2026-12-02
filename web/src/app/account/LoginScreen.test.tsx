// @vitest-environment jsdom
import { create } from "@bufbuild/protobuf";
import { act, cleanup, fireEvent, render, screen, waitFor } from "@testing-library/react";
import { afterEach, describe, expect, it } from "vitest";
import { LoginOutcome, LoginResponseSchema, RegisterResponseSchema } from "../../gen/shj/v1/account_pb";
import { ErrorCode } from "../../gen/shj/v1/errors_pb";
import { t } from "../../i18n";
import {
  createAccountStore,
  makeAccountError,
  type AccountClient,
  type Result,
} from "../../state/account";
import { createBufferedTelemetry } from "../../telemetry/ui-events";
import { LoginScreen } from "./LoginScreen";

afterEach(cleanup);

const PW = "pw-const";
const fail = <T,>(code: ErrorCode): Result<T> => ({ ok: false, error: makeAccountError(code, [], false) });
const okLogin: Result<ReturnType<typeof create<typeof LoginResponseSchema>>> = {
  ok: true,
  value: create(LoginResponseSchema, {
    outcome: LoginOutcome.READY,
    accountId: "a1",
    sessionToken: "tok",
    sessionExpiresAtUnixMs: 9_000_000n,
  }),
};

function setup(over: Partial<AccountClient>, prefetch?: () => void) {
  const client = {
    register: async () => ({ ok: true, value: create(RegisterResponseSchema, { accountId: "a1" }) }),
    login: async () => okLogin,
    ...over,
  } as unknown as AccountClient;
  let n = 0;
  const store = createAccountStore({ client, now: () => 1000, newRequestId: () => `q-${(n += 1)}` });
  const telemetry = createBufferedTelemetry();
  render(<LoginScreen store={store} telemetry={telemetry} now={() => 5} {...(prefetch ? { prefetch } : {})} />);
  return { store, telemetry };
}

const fill = (account: string, password: string): void => {
  fireEvent.change(screen.getByLabelText(t("loc.ui.login.account")), { target: { value: account } });
  fireEvent.change(screen.getByLabelText(t("loc.ui.login.password")), { target: { value: password } });
};
const submit = async (): Promise<void> => {
  await act(async () => {
    fireEvent.click(screen.getByRole("button", { name: t("loc.ui.login.submit_login") }));
  });
};

describe("登录页错误文案", () => {
  const cases: readonly [ErrorCode, string][] = [
    [ErrorCode.AUTH_INVALID_CREDENTIALS, "账号或密码不正确"],
    [ErrorCode.AUTH_ACCOUNT_LOCKED, "尝试过于频繁"],
    [ErrorCode.AUTH_ACCOUNT_FROZEN, "冻结"],
    [ErrorCode.MAINTENANCE, "维护"],
    [ErrorCode.VERSION_INCOMPATIBLE, "版本"],
  ];

  it.each(cases)("错误码 %i 显示各自的文案", async (code, fragment) => {
    setup({ login: async () => fail(code) });
    fill("alice", PW);
    await submit();
    const text = screen.getByRole("alert").textContent ?? "";
    expect(text).toContain(fragment);
  });

  it("五种文案互不相同", async () => {
    const texts = new Set<string>();
    for (const [code] of cases) {
      setup({ login: async () => fail(code) });
      fill("alice", PW);
      await submit();
      texts.add(screen.getByRole("alert").textContent ?? "");
      cleanup();
    }
    expect(texts.size).toBe(5);
  });

  it("维护与版本不兼容：提交按钮随后禁用，不再循环登录", async () => {
    let calls = 0;
    setup({
      login: async () => {
        calls += 1;
        return fail(ErrorCode.MAINTENANCE);
      },
    });
    fill("alice", PW);
    await submit();
    const button = screen.getByRole("button", { name: t("loc.ui.login.submit_login") });
    expect(button.getAttribute("aria-disabled")).toBe("true");
    fireEvent.click(button);
    expect(calls).toBe(1);
  });
});

describe("注册成功后自动登录失败", () => {
  it("切到登录页、账号名已填、提示注册成功请登录，且不再重复注册", async () => {
    let registers = 0;
    let logins = 0;
    setup({
      register: async () => {
        registers += 1;
        return { ok: true, value: create(RegisterResponseSchema, { accountId: "a1" }) } as never;
      },
      login: async () => {
        logins += 1;
        await new Promise((resolve) => setTimeout(resolve, 0));
        return fail(ErrorCode.UNAVAILABLE);
      },
    });
    fireEvent.click(screen.getByRole("tab", { name: t("loc.ui.login.tab_register") }));
    fill("alice", PW);
    fireEvent.change(screen.getByLabelText(t("loc.ui.login.confirm_password")), { target: { value: PW } });
    act(() => {
      fireEvent.click(screen.getByRole("button", { name: t("loc.ui.login.submit_register") }));
    });
    await act(async () => {
      await new Promise((resolve) => setTimeout(resolve, 30));
    });
    expect(screen.getByRole("tab", { name: t("loc.ui.login.tab_login") }).getAttribute("aria-selected")).toBe("true");
    expect((screen.getByLabelText(t("loc.ui.login.account")) as HTMLInputElement).value).toBe("alice");
    expect(screen.getByRole("status").textContent).toContain(t("loc.ui.login.registered_please_login"));
    expect(screen.queryByRole("alert")).toBeNull();
    await submit();
    await act(async () => {
      await new Promise((resolve) => setTimeout(resolve, 30));
    });
    expect(registers).toBe(1);
    expect(logins).toBe(2);
  });
});

describe("顶号确认过期后回到登录页", () => {
  it("显示“确认已过期，请重新登录”", async () => {
    const client = {
      login: async () => ({
        ok: true,
        value: create(LoginResponseSchema, { outcome: LoginOutcome.TAKEOVER_REQUIRED, accountId: "a1", takeoverToken: "tk-const", takeoverExpiresAtUnixMs: 9_000_000n }),
      }),
      confirmTakeover: async () => fail(ErrorCode.AUTH_TAKEOVER_EXPIRED),
    } as unknown as AccountClient;
    const store = createAccountStore({ client, now: () => 1000, newRequestId: () => "q" });
    await store.login("alice", PW);
    await store.confirmTakeover(true);
    render(<LoginScreen store={store} telemetry={createBufferedTelemetry()} now={() => 5} />);
    expect(screen.getByRole("alert").textContent).toContain(t("loc.err.auth_takeover_expired"));
  });
});

// 总指挥 2026-12-02：登录成功后进选角页不能有背景空白闪烁——提交后、等服务器回复时就预取选角背景。
describe("提交时预取选角背景", () => {
  it("点进入后立即预取一次，不等登录结果", async () => {
    let calls = 0;
    let release: () => void = () => undefined;
    const held = new Promise<void>((r) => (release = r));
    setup({ login: async () => held.then(() => okLogin) }, () => (calls += 1));
    fill("alice", PW);
    await submit();
    expect(calls).toBe(1);
    release();
  });

  it("没传预取（开发预览、测试）时照常登录", async () => {
    const { store } = setup({});
    fill("alice", PW);
    await submit();
    await waitFor(() => expect(store.get().session.status).toBe("authenticated"));
  });
});

describe("登录页提交与埋点", () => {
  it("登录成功：会话建立，事件顺序为 opened、loaded、submitted、resulted", async () => {
    const { store, telemetry } = setup({});
    fill("alice", PW);
    await submit();
    await waitFor(() => expect(store.get().session.status).toBe("authenticated"));
    const names = telemetry.recent().map((e) => e.name);
    expect(names).toEqual(["ui.screen.opened", "ui.screen.loaded", "ui.action.submitted", "ui.action.resulted"]);
    const submitted = telemetry.recent()[2];
    const resulted = telemetry.recent()[3];
    expect(submitted).toMatchObject({ screen_id: "UI-ACC-002", action_id: "account.login" });
    expect(resulted).toMatchObject({ result: "ok", action_id: "account.login" });
    if (submitted?.name === "ui.action.submitted" && resulted?.name === "ui.action.resulted") {
      expect(resulted.request_id).toBe(submitted.request_id);
    }
  });

  it("失败：发 ui.action.resulted(error) 与 ui.error.presented，事件里没有口令", async () => {
    const { telemetry } = setup({ login: async () => fail(ErrorCode.AUTH_INVALID_CREDENTIALS) });
    fill("alice", PW);
    await submit();
    const events = telemetry.recent();
    expect(events.find((e) => e.name === "ui.action.resulted")).toMatchObject({
      result: "error",
      error_code: ErrorCode.AUTH_INVALID_CREDENTIALS,
    });
    expect(events.find((e) => e.name === "ui.error.presented")).toMatchObject({
      error_code: ErrorCode.AUTH_INVALID_CREDENTIALS,
      recoverable: true,
    });
    expect(JSON.stringify(events)).not.toContain(PW);
  });

  it("注册：先注册再用同一组凭据登录；注册失败不登录", async () => {
    const order: string[] = [];
    const { store } = setup({
      register: async () => {
        order.push("register");
        return { ok: true, value: create(RegisterResponseSchema, { accountId: "a1" }) };
      },
      login: async () => {
        order.push("login");
        return okLogin;
      },
    });
    fireEvent.click(screen.getByRole("tab", { name: t("loc.ui.login.tab_register") }));
    fill("alice", PW);
    fireEvent.change(screen.getByLabelText(t("loc.ui.login.confirm_password")), { target: { value: PW } });
    await act(async () => {
      fireEvent.click(screen.getByRole("button", { name: t("loc.ui.login.submit_register") }));
    });
    await waitFor(() => expect(store.get().session.status).toBe("authenticated"));
    expect(order).toEqual(["register", "login"]);
  });

  it("注册失败（账号名已占用）显示对应文案且不登录", async () => {
    let logins = 0;
    setup({
      register: async () => fail(ErrorCode.ACCOUNT_NAME_TAKEN),
      login: async () => {
        logins += 1;
        return okLogin;
      },
    });
    fireEvent.click(screen.getByRole("tab", { name: t("loc.ui.login.tab_register") }));
    fill("alice", PW);
    fireEvent.change(screen.getByLabelText(t("loc.ui.login.confirm_password")), { target: { value: PW } });
    await act(async () => {
      fireEvent.click(screen.getByRole("button", { name: t("loc.ui.login.submit_register") }));
    });
    expect(screen.getByRole("alert").textContent).toContain(t("loc.err.account_name_taken"));
    expect(logins).toBe(0);
  });
});
