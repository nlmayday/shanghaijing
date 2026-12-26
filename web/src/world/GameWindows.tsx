// 游戏页的系统窗口（P2-C10/C11 世界接线）：地图（M 键或点小地图）、设置（HUD 齿轮），
// 以及资产窗口（背包 B、角色 C、仓库、商店；各自的开关在 asset-windows.json，关着时不挂载、快捷键不响应）。
// 这里是开关状态与快捷键（世界包常驻）；窗口层本身在 GameWindowsLayer.tsx，有窗口打开时才加载（世界包减重，2026-12-26）。
import { useCallback, useEffect, useRef, useState } from "react";
import { panelForKey, type PanelId } from "../app/panels/panel-hotkeys";
import type { WindowId } from "../app/panels/window-layout";
import { ASSET_WINDOW_FLAGS, isAssetWindow, keyedPanels, type AssetWindowFlags } from "./asset-windows";


export type GameWindowId = Extract<WindowId, "map" | "settings" | "bag" | "character" | "warehouse" | "shop" | "teleport" | "realm" | "quest">;

export interface GameWindowsState {
  readonly open: ReadonlySet<GameWindowId>;
  readonly flags: AssetWindowFlags;
  readonly show: (id: GameWindowId) => void;
  readonly close: (id: GameWindowId) => void;
  /** 打开或关闭；开关关着的资产窗口不响应。 */
  readonly toggle: (id: GameWindowId) => void;
  /** 关掉最近打开的窗口；返回有没有关（没有窗口时为 false，Esc 据此打开系统菜单）。 */
  readonly closeTop: () => boolean;
}

const allowed = (flags: AssetWindowFlags, id: GameWindowId): boolean => !isAssetWindow(id) || flags[id];

const toggled = (s: ReadonlySet<GameWindowId>, id: GameWindowId): ReadonlySet<GameWindowId> =>
  s.has(id) ? new Set([...s].filter((x) => x !== id)) : new Set([...s, id]);

/** 打开、关闭窗口；系统窗口快捷键（panel-keys.json）开关对应窗口，焦点在输入框里时不生效。 */
/** keys：当前系统窗口键位（改键 UI-SET-002），每次按键取一次；不给用 panel-keys.json 的缺省键。 */
export function useGameWindows(enabled: boolean, flags: AssetWindowFlags = ASSET_WINDOW_FLAGS, keys?: () => Readonly<Record<PanelId, readonly string[]>>): GameWindowsState {
  const keysRef = useRef(keys);
  keysRef.current = keys;
  const [open, setOpen] = useState<ReadonlySet<GameWindowId>>(() => new Set());
  const show = useCallback((id: GameWindowId) => {
    if (allowed(flags, id)) setOpen((s) => (s.has(id) ? s : new Set([...s, id])));
  }, [flags]);
  const close = useCallback((id: GameWindowId) => setOpen((s) => new Set([...s].filter((x) => x !== id))), []);
  const toggle = useCallback((id: GameWindowId) => {
    if (allowed(flags, id)) setOpen((s) => toggled(s, id));
  }, [flags]);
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
    const keyed = keyedPanels(flags);
    const onKey = (e: KeyboardEvent): void => {
      const id = panelForKey(e, keyed, keysRef.current?.());
      if (id === null) return;
      e.preventDefault();
      setOpen((s) => toggled(s, id));
    };
    window.addEventListener("keydown", onKey);
    return () => window.removeEventListener("keydown", onKey);
  }, [enabled, flags]);
  return { open, flags, show, close, toggle, closeTop };
}
