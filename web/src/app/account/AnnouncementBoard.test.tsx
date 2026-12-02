// @vitest-environment jsdom
import { ta } from "../../i18n/account";
import { cleanup, fireEvent, render, screen } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import { t } from "../../i18n";
import { AnnouncementBoard } from "./AnnouncementBoard";
import type { AnnouncementListView } from "./login-data";

afterEach(cleanup);

const NOTES: AnnouncementListView = {
  view: "ready",
  items: [
    { id: "n1", title: "新手指引", body: "正文一", publishedAtMs: Date.UTC(2026, 10, 20, 4), priority: 0 },
    { id: "n2", title: "维护通知", body: "正文二", publishedAtMs: Date.UTC(2026, 10, 1, 4), priority: 3 },
  ],
};

describe("公告栏", () => {
  it("按优先级排序，默认都收起（只看标题）；高优先级带置顶标签；显示发布日期", () => {
    render(<AnnouncementBoard view={NOTES} onRetry={vi.fn()} />);
    const heads = screen.getAllByRole("button");
    expect(heads[0]?.textContent).toContain("维护通知");
    expect(heads[0]?.textContent).toContain(ta("loc.ui.login.notice_pinned"));
    expect(heads[0]?.textContent).toMatch(/2026-11-01/u);
    expect(screen.queryByText("正文二")).toBeNull();
    fireEvent.click(heads[0] as HTMLElement);
    expect(screen.getByText("正文二")).toBeTruthy();
  });

  it("点另一条展开它、收起原来的；再点同一条收起", () => {
    render(<AnnouncementBoard view={NOTES} onRetry={vi.fn()} />);
    fireEvent.click(screen.getByRole("button", { name: /维护通知/u }));
    fireEvent.click(screen.getByRole("button", { name: /新手指引/u }));
    expect(screen.getByText("正文一")).toBeTruthy();
    expect(screen.queryByText("正文二")).toBeNull();
    fireEvent.click(screen.getByRole("button", { name: /新手指引/u }));
    expect(screen.queryByText("正文一")).toBeNull();
  });

  it("加载中、空、错误", () => {
    render(<AnnouncementBoard view={{ view: "loading" }} onRetry={vi.fn()} />);
    expect(screen.getByRole("status").textContent).toContain(ta("loc.ui.login.notice_loading"));
    cleanup();
    render(<AnnouncementBoard view={{ view: "ready", items: [] }} onRetry={vi.fn()} />);
    expect(screen.getByText(ta("loc.ui.login.notice_empty"))).toBeTruthy();
    cleanup();
    const onRetry = vi.fn();
    render(<AnnouncementBoard view={{ view: "error" }} onRetry={onRetry} />);
    expect(screen.getByRole("alert").textContent).toContain(ta("loc.ui.login.notice_error"));
    fireEvent.click(screen.getByRole("button", { name: t("loc.ui.common.retry") }));
    expect(onRetry).toHaveBeenCalled();
  });
});
