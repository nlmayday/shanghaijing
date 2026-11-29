// @vitest-environment jsdom
import { cleanup, fireEvent, render, screen } from "@testing-library/react";
import { afterEach, describe, expect, it } from "vitest";
import Gallery, { GALLERY_CONTROLS } from "./Gallery";

afterEach(cleanup);

describe("样张页", () => {
  it("十四个控件与界面各列出五种状态", () => {
    const { container } = render(<Gallery />);
    expect(GALLERY_CONTROLS.map((c) => c.id).sort()).toEqual(
      ["button", "confirm", "create-character", "hud", "item-slot", "login", "panel", "progress", "roster", "startup-check", "tabs", "takeover", "text-field", "toast"].sort(),
    );
    for (const control of GALLERY_CONTROLS) {
      const cells = container.querySelectorAll(`[data-control="${control.id}"] [data-sample-state]`);
      const states = [...cells].map((c) => (c as HTMLElement).dataset["sampleState"]);
      expect(states, control.id).toEqual([...control.states]);
      expect(new Set(states).size, control.id).toBe(5);
    }
  });

  it("显示状态覆盖加载、空、正常、错误、禁用；按钮按服务器按钮五态", () => {
    const button = GALLERY_CONTROLS.find((c) => c.id === "button");
    expect(button?.states).toEqual(["idle", "pending", "success", "error", "disabled"]);
    for (const c of GALLERY_CONTROLS.filter((x) => x.id !== "button")) {
      expect(c.states, c.id).toEqual(["loading", "empty", "ready", "error", "disabled"]);
    }
  });

  it("可切换 844×390 与 1280×720 两种视口", () => {
    const { container } = render(<Gallery />);
    const frame = container.querySelector("[data-viewport]") as HTMLElement;
    expect(frame.dataset["viewport"]).toBe("mobile");
    fireEvent.click(screen.getByRole("button", { name: /1280/u }));
    expect(frame.dataset["viewport"]).toBe("pc");
  });
});
