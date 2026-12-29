// @vitest-environment jsdom
import { cleanup, render } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import { KeyArtBackdrop } from "./KeyArtBackdrop";
import { StartupCheckView } from "./StartupCheckView";

afterEach(cleanup);

// 测试环境里没有资源包：图片加载器桩成“清单里没有”，免得去取相对地址的清单、打印 manifest-failed。
vi.mock("../../assets/runtime", async (importOriginal) => {
  const actual = await importOriginal<Record<string, unknown>>();
  const missing = { status: "missing" } as const;
  const loader = { get: () => Promise.resolve(missing), peek: () => missing, subscribe: () => () => undefined };
  return { ...actual, getImageLoader: () => loader };
});

const noop = (): void => undefined;

describe("登录背景主视觉", () => {
  // 总指挥 2026-12-02：美术的选角背景 UI_ROLESELECT_BG_ILLUST_V001 通过，选角与建角改用它；登录仍用主视觉。压暗一律用 CSS。
  it("登录用主视觉，选角与建角用选角背景，都按资源 ID 取图；不再加载压暗版图片", () => {
    const ids = (c: HTMLElement): (string | null)[] => [...c.querySelectorAll("[data-asset-id]")].map((e) => e.getAttribute("data-asset-id"));
    const { container, rerender } = render(<KeyArtBackdrop variant="full" />);
    expect(container.querySelector(".keyart")?.getAttribute("data-variant")).toBe("full");
    expect(ids(container)).toEqual(["UI_LOGIN_KEYART_ILLUST_V001"]);
    rerender(<KeyArtBackdrop variant="dim" />);
    expect(container.querySelector(".keyart")?.getAttribute("data-variant")).toBe("dim");
    expect(ids(container)).toEqual(["UI_ROLESELECT_BG_ILLUST_V001"]);
  });
  it("图没到时仍有 CSS 画的远山、雾气与暗角三层，不是空底", () => {
    const { container } = render(<KeyArtBackdrop variant="full" />);
    for (const layer of ["keyart__sky", "keyart__mist", "keyart__vignette"]) {
      expect(container.querySelector(`.${layer}`), layer).not.toBeNull();
    }
    expect(container.querySelector(".keyart")?.getAttribute("aria-hidden")).toBe("true");
  });

  it("启动检查界面也在主视觉之上（与登录页同一张底，切换时不闪）", () => {
    const { container } = render(<StartupCheckView state={{ step: "checking" }} onRetry={noop} onReload={noop} />);
    expect(container.querySelector('.keyart[data-variant="full"]')).not.toBeNull();
  });
});

describe("登录主视觉构图（P1-C19：左侧是安静区）", () => {
  it("全亮版有左侧压暗层，面板放在安静区里仍看得清；低亮度版不需要", () => {
    const { container, rerender } = render(<KeyArtBackdrop variant="full" />);
    expect(container.querySelector(".keyart__quiet")).not.toBeNull();
    rerender(<KeyArtBackdrop variant="dim" />);
    expect(container.querySelector(".keyart__quiet")).toBeNull();
  });

  it("启动检查与登录：标志在左上，面板在中部舞台里（PC 布局）", () => {
    const { container } = render(<StartupCheckView state={{ step: "checking" }} onRetry={noop} onReload={noop} />);
    const screen = container.querySelector(".acct-screen");
    const kids = [...(screen?.children ?? [])].map((e) => e.className);
    expect(kids.some((c) => c.includes("acct-brand"))).toBe(true);
    expect(container.querySelector(".acct-stage .acct-card")).not.toBeNull();
  });
});
