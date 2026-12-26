// 教学提示条给系统窗口让开（总指挥 2026-12-26）：提示条在 HUD 层、窗口在面板层，窗口开在上方时会把提示条盖住半截。
// 窗口可拖动、会记住位置，所以量页面上的实际位置：有窗口开着时定时量一次，与提示条重叠就让开，挪开或关掉再出现。
import { useEffect, useState } from "react";

export interface Box {
  readonly left: number;
  readonly top: number;
  readonly right: number;
  readonly bottom: number;
}

/** 有窗口时量位置的间隔（拖动窗口后最多这么久提示条回来或让开）。 */
const MEASURE_MS = 250;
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

/** windowsOpen：开着的系统窗口数；没有窗口时不量、不让开。 */
export function useHintYield(windowsOpen: number): boolean {
  const [covered, setCovered] = useState(false);
  useEffect(() => {
    if (windowsOpen === 0) {
      setCovered(false);
      return undefined;
    }
    const check = (): void => setCovered(measure());
    check();
    const timer = window.setInterval(check, MEASURE_MS);
    return () => window.clearInterval(timer);
  }, [windowsOpen]);
  return covered;
}
