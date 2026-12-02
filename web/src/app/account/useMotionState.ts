import { useEffect, useState, type CSSProperties } from "react";
import config from "./ambience-config.json";
import { motionAllowed, readMotionSetting } from "./ambience-motion";

export interface MotionState {
  /** 动效是否开（设置与系统减弱动效都允许）。 */
  readonly motion: boolean;
  /** 页面不可见：动画暂停。 */
  readonly paused: boolean;
}

const REDUCE_QUERY = "(prefers-reduced-motion: reduce)";

function reducedMotion(): boolean {
  return typeof window !== "undefined" && typeof window.matchMedia === "function" && window.matchMedia(REDUCE_QUERY).matches;
}

function localStorageOrNull(): Pick<Storage, "getItem"> | null {
  try {
    return typeof window === "undefined" ? null : window.localStorage;
  } catch {
    return null;
  }
}

function read(): MotionState {
  return {
    motion: motionAllowed({ reducedMotion: reducedMotion(), setting: readMotionSetting(localStorageOrNull()) }),
    paused: typeof document !== "undefined" && document.hidden,
  };
}

// 登录、选角、建角的动效状态：进页面时读一次设置；页面隐藏或回来、系统减弱动效变化时重读。
export function useMotionState(): MotionState {
  const [state, setState] = useState<MotionState>(read);
  useEffect(() => {
    const update = (): void => {
      const next = read();
      setState((prev) => (prev.motion === next.motion && prev.paused === next.paused ? prev : next));
    };
    document.addEventListener("visibilitychange", update);
    const mq = typeof window.matchMedia === "function" ? window.matchMedia(REDUCE_QUERY) : null;
    mq?.addEventListener("change", update);
    update();
    return () => {
      document.removeEventListener("visibilitychange", update);
      mq?.removeEventListener("change", update);
    };
  }, []);
  return state;
}

/** 屏幕根节点上的动效标记与参数变量：data-motion、data-paused，以及面板淡入、立绘淡入、脚下光晕的参数。 */
export function motionAttrs(m: MotionState): { readonly "data-motion": "on" | "off"; readonly "data-paused": boolean; readonly style: CSSProperties } {
  const vars: Record<string, string> = {
    "--amb-panel-dur": `${config.login.panelIn.durationMs}ms`,
    "--amb-panel-rise": `calc(${config.login.panelIn.riseU} * var(--u))`,
    "--amb-portrait-dur": `${config.roster.portraitIn.durationMs}ms`,
    "--amb-portrait-shift": `calc(${config.roster.portraitIn.shiftU} * var(--u))`,
    "--amb-foot-period": `${config.roster.footGlowPeriodS}s`,
  };
  return { "data-motion": m.motion ? "on" : "off", "data-paused": m.paused, style: vars as CSSProperties };
}
