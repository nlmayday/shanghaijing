// @vitest-environment jsdom
import { cleanup, fireEvent, render, screen } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import { t } from "../../i18n";
import { StartupCheckView, type StartupStep } from "./StartupCheckView";

afterEach(cleanup);

const show = (state: StartupStep, onRetry = vi.fn(), onReload = vi.fn()) => {
  render(<StartupCheckView state={state} onRetry={onRetry} onReload={onReload} />);
  return { onRetry, onReload };
};

describe("启动检查五种状态", () => {
  it("加载：检查中", () => {
    show({ step: "checking" });
    expect(screen.getByText(t("loc.ui.startup.checking"))).toBeTruthy();
  });
  it("空：尚未开始", () => {
    show({ step: "idle" });
    expect(screen.getByText(t("loc.ui.startup.idle"))).toBeTruthy();
  });
  it("正常：通过", () => {
    show({ step: "passed" });
    expect(screen.getByText(t("loc.ui.startup.passed"))).toBeTruthy();
  });
  it("错误：资源与服务不可用显示各自文案并可重试", () => {
    const { onRetry } = show({ step: "failed", kind: "unavailable" });
    expect(screen.getByRole("alert").textContent).toContain(t("loc.ui.startup.failed.unavailable"));
    fireEvent.click(screen.getByRole("button", { name: t("loc.ui.startup.retry") }));
    expect(onRetry).toHaveBeenCalled();
  });
  it("禁用：维护与版本不兼容说明原因", () => {
    show({ step: "failed", kind: "maintenance" });
    expect(screen.getByText(t("loc.ui.startup.failed.maintenance"))).toBeTruthy();
    cleanup();
    show({ step: "failed", kind: "version" });
    expect(screen.getByText(t("loc.ui.startup.failed.version"))).toBeTruthy();
  });
  it("四种失败文案互不相同", () => {
    const texts = (["assets", "unavailable", "maintenance", "version"] as const).map((k) => t(`loc.ui.startup.failed.${k}`));
    expect(new Set(texts).size).toBe(4);
  });
});
