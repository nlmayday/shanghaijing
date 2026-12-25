// @vitest-environment jsdom
import { create } from "@bufbuild/protobuf";
import { act, cleanup, fireEvent, render, screen, waitFor } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import { ListAnnouncementsResponseSchema, ListServersResponseSchema, LoginOutcome, LoginResponseSchema } from "../../gen/shj/v1/account_pb";
import { t } from "../../i18n";
import { createAccountStore, type AccountClient } from "../../state/account";
import { createBufferedTelemetry } from "../../telemetry/ui-events";
import { AccountFlow } from "./AccountFlow";
import { OrientationGuard, type OrientationSource } from "./OrientationGuard";
import type { AssetProbe, ServiceProbe, StartupProbes } from "./startup";

afterEach(cleanup);

const orientation = (portrait: boolean): OrientationSource & { set: (p: boolean) => void } => {
  let value = portrait;
  const listeners = new Set<() => void>();
  return {
    portrait: () => value,
    subscribe: (fn) => {
      listeners.add(fn);
      return () => listeners.delete(fn);
    },
    set: (p) => {
      value = p;
      listeners.forEach((fn) => fn());
    },
  };
};

function probes(results: { assets: AssetProbe; service: ServiceProbe }[]): StartupProbes & { runs: () => number } {
  let i = 0;
  return {
    runs: () => i,
    assets: async () => results[Math.min(i, results.length - 1)]?.assets ?? "ok",
    service: async () => {
      const r = results[Math.min(i, results.length - 1)]?.service ?? "ok";
      i += 1;
      return r;
    },
  };
}

function mount(p: StartupProbes, o: OrientationSource = orientation(false)) {
  const client = {
    login: async () => ({
      ok: true,
      value: create(LoginResponseSchema, {
        outcome: LoginOutcome.READY,
        accountId: "a1",
        sessionToken: "tok",
        sessionExpiresAtUnixMs: 9_000_000n,
      }),
    }),
    // 登录页打开时取区服与公告（P2-B18）
    listServers: async () => ({ ok: true, value: create(ListServersResponseSchema, {}) }),
    listAnnouncements: async () => ({ ok: true, value: create(ListAnnouncementsResponseSchema, {}) }),
  } as unknown as AccountClient;
  const store = createAccountStore({ client, now: () => 1000, newRequestId: () => "q" });
  const telemetry = createBufferedTelemetry();
  const onReload = vi.fn();
  render(
    <AccountFlow store={store} probes={p} telemetry={telemetry} now={() => 7} orientation={o} onReload={onReload}>
      <p>已登录内容</p>
    </AccountFlow>,
  );
  return { store, telemetry, onReload };
}

describe("竖屏", () => {
  it("竖屏时显示覆盖提示层，子内容不卸载但被隐藏", () => {
    render(
      <OrientationGuard source={orientation(true)}>
        <p>表单内容</p>
      </OrientationGuard>,
    );
    expect(screen.getByRole("status").textContent).toContain(t("loc.ui.orientation.rotate"));
    const content = screen.getByText("表单内容");
    expect(content.closest("[aria-hidden='true']")).not.toBeNull();
  });

  it("横屏时没有提示层，内容可见", () => {
    render(
      <OrientationGuard source={orientation(false)}>
        <p>表单内容</p>
      </OrientationGuard>,
    );
    expect(screen.queryByText(t("loc.ui.orientation.rotate"))).toBeNull();
    expect(screen.getByText("表单内容").closest("[aria-hidden='true']")).toBeNull();
  });

  it("横竖屏来回切换：已输入的内容保留", () => {
    const o = orientation(false);
    render(
      <OrientationGuard source={o}>
        <input aria-label="账号" defaultValue="" />
      </OrientationGuard>,
    );
    fireEvent.change(screen.getByLabelText("账号"), { target: { value: "alice" } });
    act(() => o.set(true));
    expect(screen.getByText(t("loc.ui.orientation.rotate"))).toBeTruthy();
    act(() => o.set(false));
    expect((screen.getByLabelText("账号") as HTMLInputElement).value).toBe("alice");
    expect(screen.queryByText(t("loc.ui.orientation.rotate"))).toBeNull();
  });

  it("登录表单输入后转竖屏再转回，账号名仍在", async () => {
    const o = orientation(false);
    mount(probes([{ assets: "ok", service: "ok" }]), o);
    const field = (await screen.findByLabelText(t("loc.ui.login.account"))) as HTMLInputElement;
    fireEvent.change(field, { target: { value: "alice" } });
    act(() => o.set(true));
    expect(screen.getByText(t("loc.ui.orientation.rotate"))).toBeTruthy();
    act(() => o.set(false));
    expect((screen.getByLabelText(t("loc.ui.login.account")) as HTMLInputElement).value).toBe("alice");
  });
});

describe("启动检查到登录", () => {
  it("检查中显示进度，通过后进入登录页，发 UI-ACC-001 的 opened 与 loaded", async () => {
    const { telemetry } = mount(probes([{ assets: "ok", service: "ok" }]));
    expect(screen.getByText(t("loc.ui.startup.checking"))).toBeTruthy();
    await screen.findByLabelText(t("loc.ui.login.account"));
    const first = telemetry.recent().filter((e) => "screen_id" in e && e.screen_id === "UI-ACC-001");
    expect(first.map((e) => e.name)).toEqual(["ui.screen.opened", "ui.screen.loaded"]);
  });

  it("维护：显示维护文案，重试后通过才进入登录", async () => {
    const p = probes([
      { assets: "ok", service: "maintenance" },
      { assets: "ok", service: "ok" },
    ]);
    mount(p);
    await screen.findByText(t("loc.ui.startup.failed.maintenance"));
    expect(screen.queryByLabelText(t("loc.ui.login.account"))).toBeNull();
    fireEvent.click(screen.getByRole("button", { name: t("loc.ui.startup.retry") }));
    await screen.findByLabelText(t("loc.ui.login.account"));
    expect(p.runs()).toBe(2);
  });

  it("版本不一致：提供刷新入口，调用 onReload", async () => {
    const { onReload } = mount(probes([{ assets: "stale", service: "ok" }]));
    await screen.findByText(t("loc.ui.startup.failed.version"));
    fireEvent.click(screen.getByRole("button", { name: t("loc.ui.startup.reload") }));
    expect(onReload).toHaveBeenCalled();
  });

  it("失败时发 ui.error.presented，且标明显示了重试", async () => {
    const { telemetry } = mount(probes([{ assets: "failed", service: "ok" }]));
    await screen.findByText(t("loc.ui.startup.failed.assets"));
    expect(telemetry.recent().find((e) => e.name === "ui.error.presented")).toMatchObject({ retry_shown: true });
  });

  it("登录成功后显示后续内容", async () => {
    mount(probes([{ assets: "ok", service: "ok" }]));
    const account = await screen.findByLabelText(t("loc.ui.login.account"));
    fireEvent.change(account, { target: { value: "alice" } });
    fireEvent.change(screen.getByLabelText(t("loc.ui.login.password")), { target: { value: "pw-const" } });
    await act(async () => {
      fireEvent.click(screen.getByRole("button", { name: t("loc.ui.login.submit_login") }));
    });
    await waitFor(() => expect(screen.getByText("已登录内容")).toBeTruthy());
  });
});
