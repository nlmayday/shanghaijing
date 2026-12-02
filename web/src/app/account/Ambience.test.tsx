// @vitest-environment jsdom
import type { ReactElement } from "react";
import { act, cleanup, render } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import config from "./ambience-config.json";
import { Ambience } from "./Ambience";
import { useMotionState } from "./useMotionState";

function MotionProbe(): ReactElement {
  const m = useMotionState();
  return <div data-testid="probe" data-motion={m.motion ? "on" : "off"} data-paused={String(m.paused)} />;
}

function setHidden(hidden: boolean): void {
  Object.defineProperty(document, "hidden", { configurable: true, get: () => hidden });
  document.dispatchEvent(new Event("visibilitychange"));
}

function mockReducedMotion(reduce: boolean): void {
  vi.stubGlobal("matchMedia", (q: string) => ({ matches: reduce && q.includes("reduce"), addEventListener: () => undefined, removeEventListener: () => undefined }));
}

beforeEach(() => {
  vi.useFakeTimers();
  mockReducedMotion(false);
  localStorage.clear();
  setHidden(false);
});

afterEach(() => {
  cleanup();
  vi.useRealTimers();
  vi.unstubAllGlobals();
  localStorage.clear();
});

describe("动效状态", () => {
  it("默认开、不暂停", () => {
    const { getByTestId } = render(<MotionProbe />);
    expect(getByTestId("probe").dataset["motion"]).toBe("on");
    expect(getByTestId("probe").dataset["paused"]).toBe("false");
  });

  it("页面不可见时暂停，回来后恢复", () => {
    const { getByTestId } = render(<MotionProbe />);
    act(() => setHidden(true));
    expect(getByTestId("probe").dataset["paused"]).toBe("true");
    act(() => setHidden(false));
    expect(getByTestId("probe").dataset["paused"]).toBe("false");
  });

  it("系统要求减弱动效：关", () => {
    mockReducedMotion(true);
    const { getByTestId } = render(<MotionProbe />);
    expect(getByTestId("probe").dataset["motion"]).toBe("off");
  });

  it("设置里界面动效关了：关", () => {
    localStorage.setItem(config.storageKey, JSON.stringify({ [config.settingId]: false }));
    const { getByTestId } = render(<MotionProbe />);
    expect(getByTestId("probe").dataset["motion"]).toBe("off");
  });
});

describe("氛围层", () => {
  it("登录场景：粒子与雾带个数来自配置，动画元素不超过 60", () => {
    const { container } = render(<Ambience scene="login" paused={false} />);
    expect(container.querySelectorAll(".amb__spark")).toHaveLength(config.login.particles.count);
    expect(container.querySelectorAll(".amb__mist")).toHaveLength(config.login.mist.length);
    expect(container.querySelectorAll(".amb *").length).toBeLessThanOrEqual(60);
  });

  it("选角场景：花瓣与灯笼", () => {
    const { container } = render(<Ambience scene="roster" paused={false} />);
    expect(container.querySelectorAll(".amb__petal")).toHaveLength(config.roster.petals.count);
    expect(container.querySelector(".amb__lantern")).not.toBeNull();
  });

  it("暂停时根节点带暂停标记", () => {
    const { container } = render(<Ambience scene="login" paused />);
    expect(container.querySelector(".amb")?.getAttribute("data-paused")).toBe("true");
  });

  it("流星按随机间隔出现：间隔内不出，到点出一条", () => {
    const { container } = render(<Ambience scene="login" paused={false} rand={() => 0} />);
    expect(container.querySelector(".amb__meteor")).toBeNull();
    act(() => void vi.advanceTimersByTime(config.login.meteor.minIntervalS * 1000 - 1));
    expect(container.querySelector(".amb__meteor")).toBeNull();
    act(() => void vi.advanceTimersByTime(2));
    expect(container.querySelectorAll(".amb__meteor")).toHaveLength(1);
  });

  it("暂停期间不排流星", () => {
    const { container } = render(<Ambience scene="login" paused rand={() => 0} />);
    act(() => void vi.advanceTimersByTime(60_000));
    expect(container.querySelector(".amb__meteor")).toBeNull();
  });
});
