// @vitest-environment jsdom
import { cleanup, render } from "@testing-library/react";
import { afterEach, describe, expect, it } from "vitest";
import { KeyArtBackdrop } from "./KeyArtBackdrop";
import { StartupCheckView } from "./StartupCheckView";

afterEach(cleanup);

const noop = (): void => undefined;

describe("登录背景主视觉", () => {
  it("登录用全亮主视觉，选角与建角用低亮度版，都按资源 ID 取图", () => {
    const { container, rerender } = render(<KeyArtBackdrop variant="full" />);
    expect(container.querySelector(".keyart")?.getAttribute("data-variant")).toBe("full");
    expect(container.querySelector("[data-asset-id]")?.getAttribute("data-asset-id")).toBe("UI_LOGIN_KEYART_ILLUST_V001");
    rerender(<KeyArtBackdrop variant="dim" />);
    expect(container.querySelector("[data-asset-id]")?.getAttribute("data-asset-id")).toBe("UI_LOGIN_KEYART_DIM_ILLUST_V001");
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
