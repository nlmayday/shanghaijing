// 教学提示条给系统窗口让开（总指挥 2026-12-26）：提示条在 HUD 层、窗口在面板层，窗口开在上方时会把提示条盖住半截。
// 窗口可拖动、会记住位置，所以量页面上的实际位置：与提示条重叠就让开，挪开或关掉再出现。
import { useEffect, useState } from "react";
import { WINDOW_LAYOUT_EVENT } from "../ui/Window";

export interface Box {
  readonly left: number;
  readonly top: number;
  readonly right: number;
  readonly bottom: number;
}

const HINT_SELECTOR = '[data-testid="tutorial-hint"]';
const WINDOW_SELECTOR = ".ui-window";

const overlaps = (a: Box, b: Box): boolean => a.left < b.right && b.left < a.right && a.top < b.bottom && b.top < a.bottom;

/** 提示条与任一窗口重叠（只挨着边不算）；量不到提示条时不让开。 */
export function hintCovered(hint: Box | null, windows: readonly Box[]): boolean {
  return hint !== null && windows.some((w) => overlaps(hint, w));
}

function measure(): boolean {
  const hint = document.querySelector(HINT_SELECTOR)?.getBoundingClientRect() ?? null;
  const windows = [...document.querySelectorAll(WINDOW_SELECTOR)].map((el) => el.getBoundingClientRect());
  return hintCovered(hint, windows);
}

/**
 * windowsOpen：开着的系统窗口数；没有窗口时不量、不让开。事件驱动（总指挥 2026-12-26，不在空闲时跑定时器）：
 * 窗口数变化、窗口布局事件（出现、关掉、拖动结束、收回视口）、页面尺寸变化时各重算一次。
 * 窗口是懒加载的，事件到时可能刚挂上或刚卸下：放到下一轮任务里再量，DOM 已就位。
 */
export function useHintYield(windowsOpen: number): boolean {
  const [covered, setCovered] = useState(false);
  useEffect(() => {
    if (windowsOpen === 0) {
      setCovered(false);
      return undefined;
    }
    let pending: number | null = null;
    const check = (): void => {
      if (pending !== null) return;
      pending = window.setTimeout(() => {
        pending = null;
        setCovered(measure());
      }, 0);
    };
    check();
    window.addEventListener(WINDOW_LAYOUT_EVENT, check);
    const page = typeof ResizeObserver === "undefined" ? null : new ResizeObserver(check);
    page?.observe(document.documentElement);
    return () => {
      if (pending !== null) window.clearTimeout(pending);
      window.removeEventListener(WINDOW_LAYOUT_EVENT, check);
      page?.disconnect();
    };
  }, [windowsOpen]);
  return covered;
}
