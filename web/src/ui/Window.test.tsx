// @vitest-environment jsdom
import { act, cleanup, fireEvent, render, screen } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import { t } from "../i18n";
import { clampWindow, Window, WINDOW_LAYOUT_EVENT, WindowStack } from "./Window";

afterEach(cleanup);

const view = { width: 1280, height: 720 };

describe("窗口位置夹取（纯函数）", () => {
  it("在视口内照原样", () => {
    expect(clampWindow({ x: 100, y: 80 }, { width: 300, height: 200 }, view, 48)).toEqual({ x: 100, y: 80 });
  });

  it("标题栏整条不能拖出视口：左右不出边；上边不出；下边至少留标题栏高度（minVisible）", () => {
    expect(clampWindow({ x: -500, y: 80 }, { width: 300, height: 200 }, view, 48).x).toBe(0);
    expect(clampWindow({ x: 1500, y: 80 }, { width: 300, height: 200 }, view, 48).x).toBe(980);
    expect(clampWindow({ x: 100, y: 900 }, { width: 300, height: 200 }, view, 48).y).toBe(672);
    expect(clampWindow({ x: 100, y: -40 }, { width: 300, height: 200 }, view, 48).y).toBe(0);
  });

  it("窗口比视口还宽时贴左边", () => {
    expect(clampWindow({ x: 200, y: 80 }, { width: 1400, height: 200 }, view, 48).x).toBe(0);
  });
});

function pointer(el: Element, type: string, x: number, y: number): void {
  fireEvent(el, Object.assign(new MouseEvent(type, { bubbles: true, clientX: x, clientY: y, button: 0 }), { pointerId: 1 }));
}

describe("窗口式面板（Window，P1-C19）", () => {
  const open = (onClose = vi.fn()) =>
    render(
      <WindowStack>
        <Window title="背包" view="ready" initial={{ x: 100, y: 80 }} widthU={300} onClose={onClose}>
          <p>内容</p>
        </Window>
        <Window title="角色" view="ready" initial={{ x: 500, y: 80 }} widthU={300}>
          <p>属性</p>
        </Window>
      </WindowStack>,
    );
  const win = (title: string): HTMLElement => screen.getByRole("dialog", { name: title });

  it("最上层的窗口标 data-focused（边框加辉光），其余不标；点哪扇哪扇变成焦点（WINDOW_SPEC 第 12 节，总指挥 2026-12-25）", () => {
    open();
    expect(win("角色").dataset["focused"]).toBe("true");
    expect(win("背包").dataset["focused"]).toBeUndefined();
    pointer(win("背包"), "pointerdown", 120, 120);
    expect(win("背包").dataset["focused"]).toBe("true");
    expect(win("角色").dataset["focused"]).toBeUndefined();
  });

  it("按住标题栏拖动：窗口跟着移动", () => {
    open();
    const header = win("背包").querySelector(".ui-panel__header") as HTMLElement;
    pointer(header, "pointerdown", 110, 90);
    pointer(header, "pointermove", 160, 130);
    pointer(header, "pointerup", 160, 130);
    expect(win("背包").dataset["x"]).toBe("150");
    expect(win("背包").dataset["y"]).toBe("120");
  });

  it("给了 memoryKey：拖动后的位置记住，关掉再打开落在上次的位置（总指挥 2026-12-16）；没给的照默认落点", () => {
    const mount = (memoryKey?: string) =>
      render(
        <Window title="境界" view="ready" initial={{ x: 100, y: 80 }} widthU={300} {...(memoryKey === undefined ? {} : { memoryKey })}>
          <p>内容</p>
        </Window>,
      );
    const first = mount("test-realm");
    const header = win("境界").querySelector(".ui-panel__header") as HTMLElement;
    pointer(header, "pointerdown", 110, 90);
    pointer(header, "pointermove", 210, 140);
    pointer(header, "pointerup", 210, 140);
    first.unmount();
    mount("test-realm");
    expect(win("境界").dataset["x"]).toBe("200");
    expect(win("境界").dataset["y"]).toBe("130");
    cleanup();
    mount();
    expect(win("境界").dataset["x"]).toBe("100");
  });

  it("浏览器窗口缩小后，超出视口的窗口收回视口内；没超出的不动（总指挥 2026-12-02）", () => {
    const was = { w: window.innerWidth, h: window.innerHeight };
    open();
    try {
      Object.defineProperty(window, "innerWidth", { configurable: true, value: 420 });
      Object.defineProperty(window, "innerHeight", { configurable: true, value: 300 });
      act(() => void window.dispatchEvent(new Event("resize")));
      expect(win("角色").dataset["x"]).toBe("420");
      expect(win("背包").dataset["x"]).toBe("100");
      Object.defineProperty(window, "innerHeight", { configurable: true, value: 60 });
      act(() => void window.dispatchEvent(new Event("resize")));
      expect(Number(win("背包").dataset["y"])).toBeLessThan(80);
    } finally {
      Object.defineProperty(window, "innerWidth", { configurable: true, value: was.w });
      Object.defineProperty(window, "innerHeight", { configurable: true, value: was.h });
    }
  });

  it("没拖过的窗口：默认落点变了（浏览器窗口尺寸变化后调用方按新视口重算）就挪到新落点；拖过的不动（总指挥 2026-12-28：1280 下不压小地图按钮列）", () => {
    const mount = (x: number) => <Window title="地图" view="ready" initial={{ x, y: 80 }} widthU={300}><p>内容</p></Window>;
    const r = render(mount(480));
    r.rerender(mount(122));
    expect(win("地图").dataset["x"]).toBe("122");
    const header = win("地图").querySelector(".ui-panel__header") as HTMLElement;
    pointer(header, "pointerdown", 130, 90);
    pointer(header, "pointermove", 180, 90);
    pointer(header, "pointerup", 180, 90);
    r.rerender(mount(300));
    expect(win("地图").dataset["x"]).toBe("172");
  });

  // 总指挥 2026-12-26：教学提示条让开改为事件驱动，窗口管理器在窗口出现、关掉、拖动结束时发“窗口布局变了”。
  it("窗口出现、拖动结束、关掉时发窗口布局事件；拖动途中不发", () => {
    const seen = vi.fn();
    window.addEventListener(WINDOW_LAYOUT_EVENT, seen);
    try {
      const r = open();
      expect(seen).toHaveBeenCalled();
      seen.mockClear();
      const header = win("背包").querySelector(".ui-panel__header") as HTMLElement;
      pointer(header, "pointerdown", 110, 90);
      pointer(header, "pointermove", 160, 130);
      expect(seen).not.toHaveBeenCalled();
      pointer(header, "pointerup", 160, 130);
      expect(seen).toHaveBeenCalledTimes(1);
      seen.mockClear();
      r.unmount();
      expect(seen).toHaveBeenCalled();
    } finally {
      window.removeEventListener(WINDOW_LAYOUT_EVENT, seen);
    }
  });

  it("在内容区按下不拖动", () => {
    open();
    const body = screen.getByText("内容");
    pointer(body, "pointerdown", 110, 200);
    pointer(body, "pointermove", 300, 300);
    expect(win("背包").dataset["x"]).toBe("100");
  });

  it("点哪个窗口哪个到最上层", () => {
    open();
    const before = Number(win("背包").dataset["z"]);
    pointer(screen.getByText("内容"), "pointerdown", 110, 200);
    expect(Number(win("背包").dataset["z"])).toBeGreaterThan(Number(win("角色").dataset["z"]));
    expect(Number(win("背包").dataset["z"])).toBeGreaterThan(before);
  });

  it("关闭按钮与 Esc 都关闭窗口", () => {
    const onClose = vi.fn();
    open(onClose);
    fireEvent.click(screen.getAllByRole("button", { name: t("loc.ui.common.close") })[0] as HTMLElement);
    fireEvent.keyDown(win("背包"), { key: "Escape" });
    expect(onClose).toHaveBeenCalledTimes(2);
  });
});

describe("样张预览", () => {
  // 巡检 2026-12-29（总指挥裁定 2）：1280 下窗口整体缩到 0.8，浏览器窗口尺寸变了跟着变；就地排版（样张页）不缩。
  it("窗口按视口宽度整体缩放（--win-scale）；视口变化时跟着变；inline 不缩", () => {
    const was = window.innerWidth;
    try {
      Object.defineProperty(window, "innerWidth", { configurable: true, value: 1280 });
      render(
        <>
          <Window title="背包" view="ready" initial={{ x: 10, y: 10 }} widthU={240}>
            <p>内容</p>
          </Window>
          <Window inline title="样张" view="ready" initial={{ x: 0, y: 0 }} widthU={240}>
            <p>内容</p>
          </Window>
        </>,
      );
      const bag = screen.getByRole("dialog", { name: "背包" });
      expect(bag.style.getPropertyValue("--win-scale")).toBe("0.8");
      expect(screen.getByRole("dialog", { name: "样张" }).style.getPropertyValue("--win-scale")).toBe("1");
      Object.defineProperty(window, "innerWidth", { configurable: true, value: 1920 });
      act(() => void window.dispatchEvent(new Event("resize")));
      expect(bag.style.getPropertyValue("--win-scale")).toBe("1");
    } finally {
      Object.defineProperty(window, "innerWidth", { configurable: true, value: was });
    }
  });

  it("inline 时就地排版（不固定定位），标题栏仍可见", () => {
    render(
      <Window inline title="背包" view="ready" initial={{ x: 0, y: 0 }} widthU={240}>
        <p>内容</p>
      </Window>,
    );
    expect(screen.getByRole("dialog", { name: "背包" }).classList.contains("ui-window--inline")).toBe(true);
  });

  it("按内容自适应高度：给最小、最大高度时不定高，高度在两者之间随内容变，超出最大高度在正文里滚动", () => {
    render(
      <Window title="境界" view="ready" initial={{ x: 0, y: 0 }} widthU={300} minHeightU={240} maxHeightU={452}>
        <p>内容</p>
      </Window>,
    );
    const win = screen.getByRole("dialog", { name: "境界" });
    expect(win.dataset["fitHeight"]).toBe("true");
    expect(win.dataset["fixedHeight"]).toBeUndefined();
    expect(win.style.getPropertyValue("--win-min-h")).toBe("240");
    expect(win.style.getPropertyValue("--win-max-h")).toBe("452");
  });
});
