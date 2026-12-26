// @vitest-environment jsdom
import { ta } from "../../i18n/account";
import { create } from "@bufbuild/protobuf";
import { act, cleanup, fireEvent, render, screen, waitFor } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import { GetRegistrationAgreementResponseSchema, ListAnnouncementsResponseSchema, ListServersResponseSchema, LoginOutcome, LoginResponseSchema, RegisterResponseSchema, ServerStatus } from "../../gen/shj/v1/account_pb";
import { ErrorCode } from "../../gen/shj/v1/errors_pb";
import { t } from "../../i18n";
import {
  createAccountStore,
  makeAccountError,
  type AccountClient,
  type Result,
} from "../../state/account";
import { createBufferedTelemetry } from "../../telemetry/ui-events";
import { type ServerListView } from "./login-data";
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

/** 注册页打开时异步取协议：等它到了再勾选。 */
async function agree(): Promise<void> {
  const box = await screen.findByRole("checkbox", { name: t("loc.ui.login.agree") });
  await waitFor(() => expect(screen.queryByText(t("loc.ui.login.agreement_loading"))).toBeNull());
  fireEvent.click(box);
}

const QINGQIU = create(ListServersResponseSchema, { servers: [{ serverId: "server_qingqiu", nameKey: "loc.server.qingqiu.name", status: ServerStatus.NEW, recommended: true }] });
const WELCOME = create(ListAnnouncementsResponseSchema, {
  announcements: [{ announcementId: "notice_p2_welcome", titleKey: "loc.notice.p2_welcome.title", bodyKey: "loc.notice.p2_welcome.body", publishedAtUnixMs: 1n, priority: 100 }],
});

/** 区服与公告（P2-B18）：自建客户端的用例也要带上，登录页打开就会取。 */
const PORTAL = {
  listServers: async () => ({ ok: true, value: QINGQIU }),
  listAnnouncements: async () => ({ ok: true, value: WELCOME }),
};

function setup(over: Partial<AccountClient>, prefetch?: () => void) {
  const client = {
    register: async () => ({ ok: true, value: create(RegisterResponseSchema, { accountId: "a1" }) }),
    login: async () => okLogin,
    registrationAgreement: async () => ({ ok: true, value: create(GetRegistrationAgreementResponseSchema, { agreementVersion: 1, documentKey: "loc.agreement.v1.body" }) }),
    ...PORTAL,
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
    fireEvent.click(screen.getByRole("button", { name: t("loc.ui.login.to_register") }));
    fill("alice", PW);
    fireEvent.change(screen.getByLabelText(t("loc.ui.login.confirm_password")), { target: { value: PW } });
    await agree();
    act(() => {
      fireEvent.click(screen.getByRole("button", { name: t("loc.ui.login.submit_register") }));
    });
    // 不按固定时长等：高负载下注册→自动登录→失败回退可能超过 30 毫秒（2026-12-26 子代理检查里偶发失败）。
    await waitFor(() => expect(screen.getByRole("status").textContent).toContain(t("loc.ui.login.registered_please_login")));
    expect(screen.getByRole("button", { name: t("loc.ui.login.to_register") })).toBeTruthy();
    expect((screen.getByLabelText(t("loc.ui.login.account")) as HTMLInputElement).value).toBe("alice");
    expect(screen.getByRole("status").textContent).toContain(t("loc.ui.login.registered_please_login"));
    expect(screen.queryByRole("alert")).toBeNull();
    await submit();
    await waitFor(() => expect(logins).toBe(2));
    expect(registers).toBe(1);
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
      ...PORTAL,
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
    fireEvent.click(screen.getByRole("button", { name: t("loc.ui.login.to_register") }));
    fill("alice", PW);
    fireEvent.change(screen.getByLabelText(t("loc.ui.login.confirm_password")), { target: { value: PW } });
    await agree();
    await act(async () => {
      fireEvent.click(screen.getByRole("button", { name: t("loc.ui.login.submit_register") }));
    });
    await waitFor(() => expect(store.get().session.status).toBe("authenticated"));
    expect(order).toEqual(["register", "login"]);
  });

  // P2-B18：注册页打开时取协议版本，注册时原样带上。
  it("注册带上协议接口给的版本号", async () => {
    const register = vi.fn(async () => ({ ok: true, value: create(RegisterResponseSchema, { accountId: "a1" }) }));
    const registrationAgreement = vi.fn(async () => ({ ok: true, value: create(GetRegistrationAgreementResponseSchema, { agreementVersion: 4, documentKey: "loc.agreement.v1.body" }) }));
    setup({ register, registrationAgreement } as never);
    fireEvent.click(screen.getByRole("button", { name: t("loc.ui.login.to_register") }));
    fill("alice", PW);
    fireEvent.change(screen.getByLabelText(t("loc.ui.login.confirm_password")), { target: { value: PW } });
    await agree();
    await act(async () => {
      fireEvent.click(screen.getByRole("button", { name: t("loc.ui.login.submit_register") }));
    });
    expect(register).toHaveBeenCalledWith("alice", PW, 4);
    expect(registrationAgreement).toHaveBeenCalledTimes(1);
  });

  it("注册被拒“需要同意协议”（协议已换版）：重取协议，显示对应文案", async () => {
    const registrationAgreement = vi.fn(async () => ({ ok: true, value: create(GetRegistrationAgreementResponseSchema, { agreementVersion: 1, documentKey: "loc.agreement.v1.body" }) }));
    setup({ register: async () => fail(ErrorCode.ACCOUNT_AGREEMENT_REQUIRED), registrationAgreement } as never);
    fireEvent.click(screen.getByRole("button", { name: t("loc.ui.login.to_register") }));
    fill("alice", PW);
    fireEvent.change(screen.getByLabelText(t("loc.ui.login.confirm_password")), { target: { value: PW } });
    await agree();
    await act(async () => {
      fireEvent.click(screen.getByRole("button", { name: t("loc.ui.login.submit_register") }));
    });
    await waitFor(() => expect(registrationAgreement).toHaveBeenCalledTimes(2));
    expect(screen.getByRole("alert").textContent).toContain(t("loc.err.account_agreement_required"));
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
    fireEvent.click(screen.getByRole("button", { name: t("loc.ui.login.to_register") }));
    fill("alice", PW);
    fireEvent.change(screen.getByLabelText(t("loc.ui.login.confirm_password")), { target: { value: PW } });
    await agree();
    await act(async () => {
      fireEvent.click(screen.getByRole("button", { name: t("loc.ui.login.submit_register") }));
    });
    expect(screen.getByRole("alert").textContent).toContain(t("loc.err.account_name_taken"));
    expect(logins).toBe(0);
  });
});

describe("登录页区服、公告与版本号", () => {
  it("显示公告栏、区服行（默认推荐区服）与版本号", async () => {
    setup({});
    expect(screen.getByRole("complementary", { name: ta("loc.ui.login.notice_title") })).toBeTruthy();
    // P2-B18：区服取自 ListServers（不再是假数据）
    await waitFor(() => expect(screen.getByRole("button", { name: new RegExp(ta("loc.ui.login.server_change"), "u") }).textContent).toContain(ta("loc.server.qingqiu.name")));
  });

  // P2-B18：区服与公告取自服务端；取不到显示错误与重试，重试再取一次。
  it("公告取自 ListAnnouncements；区服与公告取失败都能重试", async () => {
    const fail = { ok: false, error: { code: ErrorCode.UNAVAILABLE, message: "", fieldPaths: [], retryable: true } };
    let serverCalls = 0;
    let noticeCalls = 0;
    const listServers = vi.fn(async () => ((serverCalls += 1) === 1 ? fail : { ok: true, value: QINGQIU }));
    const listAnnouncements = vi.fn(async () => ((noticeCalls += 1) === 1 ? fail : { ok: true, value: WELCOME }));
    setup({ listServers, listAnnouncements } as never);
    const retries = await screen.findAllByRole("button", { name: t("loc.ui.common.retry") });
    expect(retries).toHaveLength(2);
    for (const b of retries) fireEvent.click(b);
    await screen.findByText(ta("loc.notice.p2_welcome.title"));
    await waitFor(() => expect(screen.getByRole("button", { name: new RegExp(ta("loc.ui.login.server_change"), "u") }).textContent).toContain(ta("loc.server.qingqiu.name")));
    expect(listServers).toHaveBeenCalledTimes(2);
    expect(listAnnouncements).toHaveBeenCalledTimes(2);
  });

  it("没填完账号密码：进入游戏是待填写态（保持外形只降亮度）；所选区服维护：真正禁用", () => {
    const store = createAccountStore({ client: { ...PORTAL } as unknown as AccountClient, now: () => 1000, newRequestId: () => "q" });
    const { unmount } = render(<LoginScreen store={store} telemetry={createBufferedTelemetry()} now={() => 5} />);
    expect(screen.getByRole("button", { name: t("loc.ui.login.submit_login") }).dataset["awaiting"]).toBe("true");
    unmount();
    const servers: ServerListView = { view: "ready", servers: [{ id: "m", name: "维护区", status: "maintenance", recommended: false }] };
    render(<LoginScreen store={store} telemetry={createBufferedTelemetry()} now={() => 5} servers={servers} />);
    fill("alice", PW);
    const button = screen.getByRole("button", { name: t("loc.ui.login.submit_login") });
    expect(button.getAttribute("aria-disabled")).toBe("true");
    expect(button.dataset["awaiting"]).toBeUndefined();
  });

  it("所选区服在维护：进入游戏禁用并说明，点击不登录", async () => {
    let logins = 0;
    const servers: ServerListView = { view: "ready", servers: [{ id: "m", name: "维护区", status: "maintenance", recommended: false }] };
    const client = { login: async () => { logins += 1; return okLogin; }, ...PORTAL } as unknown as AccountClient;
    const store = createAccountStore({ client, now: () => 1000, newRequestId: () => "q" });
    render(<LoginScreen store={store} telemetry={createBufferedTelemetry()} now={() => 5} servers={servers} />);
    fill("alice", PW);
    expect(screen.getByText(ta("loc.ui.login.server_maintenance"))).toBeTruthy();
    await submit();
    expect(logins).toBe(0);
  });

  it("记住账号：登录成功后下次打开自动填入；取消勾选则清除", async () => {
    const data = new Map<string, string>();
    const storage = { getItem: (k: string) => data.get(k) ?? null, setItem: (k: string, v: string) => void data.set(k, v), removeItem: (k: string) => void data.delete(k) };
    const client = { login: async () => okLogin, ...PORTAL } as unknown as AccountClient;
    const store = createAccountStore({ client, now: () => 1000, newRequestId: () => "q" });
    const view = render(<LoginScreen store={store} telemetry={createBufferedTelemetry()} now={() => 5} storage={storage} />);
    fireEvent.click(screen.getByRole("checkbox", { name: t("loc.ui.login.remember") }));
    fill("alice", PW);
    await submit();
    await waitFor(() => expect([...data.values()]).toEqual(["alice"]));
    view.unmount();
    render(<LoginScreen store={store} telemetry={createBufferedTelemetry()} now={() => 5} storage={storage} />);
    expect((screen.getByLabelText(t("loc.ui.login.account")) as HTMLInputElement).value).toBe("alice");
  });

  it("显示传入的版本号", () => {
    const store = createAccountStore({ client: { ...PORTAL } as unknown as AccountClient, now: () => 1000, newRequestId: () => "q" });
    render(<LoginScreen store={store} telemetry={createBufferedTelemetry()} now={() => 5} version="9.9.9" storage={null} />);
    expect(screen.getByText(t("loc.ui.login.version", { version: "9.9.9" }))).toBeTruthy();
  });
});

describe("登录页版式（概念图结构）", () => {
  it("面板自上而下：账号、密码、记住账号、进入游戏、区服、公告", async () => {
    setup({});
    // 区服行在 ListServers 到了以后才出现（P2-B18）
    await screen.findByRole("button", { name: new RegExp(ta("loc.ui.login.server_change"), "u") });
    const order = [
      screen.getByLabelText(t("loc.ui.login.account")),
      screen.getByLabelText(t("loc.ui.login.password")),
      screen.getByRole("checkbox", { name: t("loc.ui.login.remember") }),
      screen.getByRole("button", { name: t("loc.ui.login.submit_login") }),
      screen.getByRole("button", { name: new RegExp(ta("loc.ui.login.server_change"), "u") }),
      screen.getByRole("complementary", { name: ta("loc.ui.login.notice_title") }),
    ];
    for (let i = 1; i < order.length; i += 1) {
      const rel = (order[i - 1] as HTMLElement).compareDocumentPosition(order[i] as HTMLElement);
      expect(rel & Node.DOCUMENT_POSITION_FOLLOWING, `第 ${i} 项应在第 ${i - 1} 项之后`).toBeTruthy();
    }
    expect(screen.getByRole("button", { name: t("loc.ui.login.submit_login") }).closest(".acct-card")).not.toBeNull();
  });

  it("注册页没有区服与公告", () => {
    setup({});
    fireEvent.click(screen.getByRole("button", { name: t("loc.ui.login.to_register") }));
    expect(screen.queryByRole("complementary")).toBeNull();
    expect(screen.queryByRole("listbox")).toBeNull();
  });
});

describe("登录页只加载一张背景图", () => {
  it("渲染后引用的图片资源 ID 只有登录主视觉与标志图（登录与注册一样）", () => {
    setup({});
    const ids = [...document.querySelectorAll("[data-asset-id]")].map((e) => e.getAttribute("data-asset-id")).sort();
    expect(ids).toEqual(["UI_LOGIN_KEYART_ILLUST_V001", "UI_LOGO_DEFAULT_EMBLEM_V002"].sort());
    fireEvent.click(screen.getByRole("button", { name: t("loc.ui.login.to_register") }));
    expect([...document.querySelectorAll("[data-asset-id]")].map((e) => e.getAttribute("data-asset-id")).sort()).toEqual(["UI_LOGIN_KEYART_ILLUST_V001", "UI_LOGO_DEFAULT_EMBLEM_V002"].sort());
  });
});
