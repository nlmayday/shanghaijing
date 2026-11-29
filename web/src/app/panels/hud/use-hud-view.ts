import { useEffect, useState } from "react";
import { sameHudView } from "./hud-model";
import type { HudView } from "./hud-types";

/**
 * 按固定间隔读取展示数据，内容没变就不触发渲染（状态层 20 Hz 同步，HUD 不跟着重渲染）。
 * subscribe 用于选中变化等需要马上看到的时刻。
 */
export function useHudView(
  read: () => HudView,
  pollMs: number,
  subscribe?: (refresh: () => void) => () => void,
): HudView {
  const [view, setView] = useState<HudView>(read);

  useEffect(() => {
    const pull = (): void => {
      const next = read();
      setView((prev) => (sameHudView(prev, next) ? prev : next));
    };
    const timer = window.setInterval(pull, pollMs);
    const off = subscribe?.(pull);
    return () => {
      window.clearInterval(timer);
      off?.();
    };
  }, [read, pollMs, subscribe]);

  return view;
}
