// @vitest-environment jsdom
import { cleanup, fireEvent, render, screen } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import { t } from "../../i18n";
import { StaleNotice } from "./StaleNotice";

afterEach(cleanup);

// 总指挥 2026-12-02：部署后提示刷新是对的，但不要挡在屏幕上方正中；改成右上角小地图下方的小提示条，可以关闭，方案 C 风格。
describe("资源已更新提示条", () => {
  it("显示提示文字，点“刷新”刷新页面，点关闭收起", () => {
    const onRefresh = vi.fn();
    const onClose = vi.fn();
    render(<StaleNotice onRefresh={onRefresh} onClose={onClose} />);
    expect(screen.getByRole("status").textContent).toContain(t("loc.ui.assets.stale"));
    fireEvent.click(screen.getByRole("button", { name: t("loc.ui.assets.refresh") }));
    expect(onRefresh).toHaveBeenCalledTimes(1);
    fireEvent.click(screen.getByRole("button", { name: t("loc.ui.assets.dismiss") }));
    expect(onClose).toHaveBeenCalledTimes(1);
  });

  it("贴在右上角，不在屏幕正中", () => {
    render(<StaleNotice onRefresh={vi.fn()} onClose={vi.fn()} />);
    expect(screen.getByRole("status").classList.contains("stale-notice")).toBe(true);
  });
});
