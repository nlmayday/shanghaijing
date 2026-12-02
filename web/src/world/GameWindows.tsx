// 游戏页的系统窗口（P2-C10/C11 世界接线）：地图（M 键或点小地图）、设置（HUD 齿轮）。
// 两个窗口各自懒加载成面板分包；窗口层与 HUD 同一套单位缩放（data-viewport="hud-pc"），默认落点取 window-layout。
import { lazy, Suspense, useCallback, useEffect, useRef, useState, type ReactElement } from "react";
import { panelForKey, type PanelId } from "../app/panels/panel-hotkeys";
import type { HudMapShape } from "../app/panels/hud/hud-types";
import type { DeviceSettingsStore } from "../app/panels/settings/settings-store";
import { defaultWindowRect, designToViewport, type WindowId } from "../app/panels/window-layout";
import type { BakedMap } from "./predict";

const GameMapWindow = lazy(() => import("../app/panels/map/GameMapWindow"));
const GameSettingsWindow = lazy(() => import("../app/panels/settings/GameSettingsWindow"));

export type GameWindowId = Extract<WindowId, "map" | "settings">;

/** 已经接上快捷键的窗口（背包、角色等合同落地后再加）。 */
const KEYED: readonly PanelId[] = ["map"];

export interface GameWindowsState {
  readonly open: ReadonlySet<GameWindowId>;
  readonly show: (id: GameWindowId) => void;
  readonly close: (id: GameWindowId) => void;
  /** 关掉最近打开的窗口；返回有没有关（没有窗口时为 false，Esc 据此打开系统菜单）。 */
  readonly closeTop: () => boolean;
}

/** 打开、关闭窗口；系统窗口快捷键（panel-keys.json）开关对应窗口，焦点在输入框里时不生效。 */
export function useGameWindows(enabled: boolean): GameWindowsState {
  const [open, setOpen] = useState<ReadonlySet<GameWindowId>>(() => new Set());
  const show = useCallback((id: GameWindowId) => setOpen((s) => (s.has(id) ? s : new Set([...s, id]))), []);
  const close = useCallback((id: GameWindowId) => setOpen((s) => new Set([...s].filter((x) => x !== id))), []);
  const latest = useRef(open);
  latest.current = open;
  const closeTop = useCallback((): boolean => {
    const ids = [...latest.current];
    if (ids.length === 0) return false;
    const next = new Set(ids.slice(0, -1));
    latest.current = next;
    setOpen(next);
    return true;
  }, []);
  useEffect(() => {
    if (!enabled) return undefined;
    const onKey = (e: KeyboardEvent): void => {
      const id = panelForKey(e, KEYED);
      if (id !== "map") return;
      e.preventDefault();
      setOpen((s) => (s.has(id) ? new Set([...s].filter((x) => x !== id)) : new Set([...s, id])));
    };
    window.addEventListener("keydown", onKey);
    return () => window.removeEventListener("keydown", onKey);
  }, [enabled]);
  return { open, show, close, closeTop };
}

export interface GameWindowsProps {
  readonly state: GameWindowsState;
  readonly bake: BakedMap;
  readonly shape: HudMapShape;
  readonly readSelf: () => { readonly x: number; readonly y: number; readonly facingMdeg?: number };
  readonly device: DeviceSettingsStore;
  readonly accountLocal: DeviceSettingsStore;
}

const at = (id: WindowId): { x: number; y: number } => designToViewport(defaultWindowRect(id), { width: window.innerWidth, height: window.innerHeight });

export function GameWindows({ state, bake, shape, readSelf, device, accountLocal }: GameWindowsProps): ReactElement | null {
  if (state.open.size === 0) return null;
  return (
    <div data-viewport="hud-pc" data-testid="game-windows">
      {/* 不包 WindowStack：它在共享 ui 模块里，世界分包直接引用会把窗口模块拉进首屏；窗口按全局计数置顶。 */}
      <Suspense fallback={null}>
        {state.open.has("map") ? <GameMapWindow bake={bake} shape={shape} readSelf={readSelf} initial={at("map")} onClose={() => state.close("map")} /> : null}
        {state.open.has("settings") ? <GameSettingsWindow device={device} accountLocal={accountLocal} initial={at("settings")} onClose={() => state.close("settings")} /> : null}
      </Suspense>
    </div>
  );
}
