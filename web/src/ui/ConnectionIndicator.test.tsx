// @vitest-environment jsdom
import { cleanup, fireEvent, render, screen } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import { ConnectionIndicator } from "./ConnectionIndicator";

afterEach(cleanup);

describe("连接状态指示（UI-HUD-009 的显示部分）", () => {
  it("每种状态都有文字与形状标识，不只靠颜色", () => {
    const statuses = ["idle", "connecting", "handshaking", "online", "reconnecting", "gave-up", "upgrade-required", "session-lost", "closed"] as const;
    for (const status of statuses) {
      const { container, unmount } = render(<ConnectionIndicator state={{ status, attempt: 2 }} onRetry={() => undefined} />);
      const el = container.querySelector("[data-connection]") as HTMLElement;
      expect(el.dataset["connection"]).toBe(status);
      expect(el.querySelector("[data-mark]")).toBeTruthy();
      expect(el.textContent?.length ?? 0).toBeGreaterThan(0);
      unmount();
    }
  });

  it("重连中显示第几次", () => {
    render(<ConnectionIndicator state={{ status: "reconnecting", attempt: 3 }} onRetry={() => undefined} />);
    expect(screen.getByText(/3/u)).toBeTruthy();
  });

  it("已放弃时提供重试，点击回调", () => {
    const onRetry = vi.fn();
    render(<ConnectionIndicator state={{ status: "gave-up", attempt: 6 }} onRetry={onRetry} />);
    fireEvent.click(screen.getByRole("button"));
    expect(onRetry).toHaveBeenCalled();
  });

  it("需要升级时显示文案，不提供重试", () => {
    render(
      <ConnectionIndicator
        state={{ status: "upgrade-required", attempt: 0, copyKey: "loc.err.version_incompatible" }}
        onRetry={() => undefined}
      />,
    );
    expect(screen.queryByRole("button")).toBeNull();
    expect(screen.getByText(/版本/u)).toBeTruthy();
  });
});
