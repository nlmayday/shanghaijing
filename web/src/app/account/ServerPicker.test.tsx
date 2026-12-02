// @vitest-environment jsdom
import { ta } from "../../i18n/account";
import { cleanup, fireEvent, render, screen, within } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import { t } from "../../i18n";
import type { ServerEntry, ServerListView } from "./login-data";
import { ServerPicker } from "./ServerPicker";

afterEach(cleanup);

const SERVERS: readonly ServerEntry[] = [
  { id: "s1", name: "青丘一区", status: "normal", recommended: true, roleCount: 2 },
  { id: "s2", name: "九嶷二区", status: "maintenance", recommended: false },
  { id: "s3", name: "昆仑三区", status: "new", recommended: false },
];

function show(view: ServerListView, over: Partial<{ selectedId: string | null; disabled: boolean }> = {}) {
  const onSelect = vi.fn();
  const onRetry = vi.fn();
  render(<ServerPicker view={view} selectedId={over.selectedId ?? "s1"} disabled={over.disabled ?? false} onSelect={onSelect} onRetry={onRetry} />);
  return { onSelect, onRetry };
}

const rowButton = (): HTMLElement => screen.getByRole("button", { name: new RegExp(ta("loc.ui.login.server_change"), "u") });

describe("区服选择", () => {
  it("收起时显示当前区服名、状态文字与推荐标签", () => {
    show({ view: "ready", servers: SERVERS });
    expect(rowButton().textContent).toContain("青丘一区");
    expect(rowButton().textContent).toContain(ta("loc.ui.login.server_status.normal"));
    expect(rowButton().textContent).toContain(ta("loc.ui.login.server_recommended"));
    expect(screen.queryByRole("listbox")).toBeNull();
  });

  it("展开后列出全部区服，各带状态文字；选择后回调并收起", () => {
    const { onSelect } = show({ view: "ready", servers: SERVERS });
    fireEvent.click(rowButton());
    const options = within(screen.getByRole("listbox")).getAllByRole("option");
    expect(options).toHaveLength(3);
    expect(options[1]?.textContent).toContain(ta("loc.ui.login.server_status.maintenance"));
    expect(options[0]?.textContent).toContain(ta("loc.ui.login.server_roles", { count: 2 }));
    expect(options[0]?.getAttribute("aria-selected")).toBe("true");
    fireEvent.click(options[2] as HTMLElement);
    expect(onSelect).toHaveBeenCalledWith("s3");
    expect(screen.queryByRole("listbox")).toBeNull();
  });

  it("Esc 收起列表", () => {
    show({ view: "ready", servers: SERVERS });
    fireEvent.click(rowButton());
    fireEvent.keyDown(screen.getByRole("listbox"), { key: "Escape" });
    expect(screen.queryByRole("listbox")).toBeNull();
  });

  it("加载中、空、错误（可重试）", () => {
    show({ view: "loading" });
    expect(screen.getByRole("status").textContent).toContain(ta("loc.ui.login.server_loading"));
    cleanup();
    show({ view: "ready", servers: [] }, { selectedId: null });
    expect(screen.getByText(ta("loc.ui.login.server_empty"))).toBeTruthy();
    cleanup();
    const { onRetry } = show({ view: "error" });
    expect(screen.getByRole("alert").textContent).toContain(ta("loc.ui.login.server_error"));
    fireEvent.click(screen.getByRole("button", { name: t("loc.ui.common.retry") }));
    expect(onRetry).toHaveBeenCalledTimes(1);
  });

  it("禁用（登录进行中）：不能展开", () => {
    show({ view: "ready", servers: SERVERS }, { disabled: true });
    expect(rowButton().getAttribute("aria-disabled")).toBe("true");
    fireEvent.click(rowButton());
    expect(screen.queryByRole("listbox")).toBeNull();
  });
});
