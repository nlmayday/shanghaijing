// 游戏页的系统窗口（P2-C10/C11 世界接线）：地图（M 键或点小地图）、设置（HUD 齿轮），
// 以及资产窗口（背包 B、角色 C、仓库、商店；各自的开关在 asset-windows.json，关着时不挂载、快捷键不响应）。
// 窗口各自懒加载成面板分包；窗口层与 HUD 同一套单位缩放（data-viewport="hud-pc"），默认落点取 window-layout。
import type { UiTelemetry } from "../telemetry/ui-events";
import type { RegionBossRow } from "../app/panels/map/map-model";
import { lazy, Suspense, useCallback, useEffect, useRef, useState, type ReactElement } from "react";
import { panelForKey, type PanelId } from "../app/panels/panel-hotkeys";
import type { KeymapStore } from "../app/keymap/keymap-store";
import type { TutorialHelpSource } from "../app/panels/settings/GameSettingsWindow";
import type { HudMapShape } from "../app/panels/hud/hud-types";
import type { AccountSettingsStore } from "../app/panels/settings/server-account-settings";
import type { DeviceSettingsStore } from "../app/panels/settings/settings-store";
import { windowOrigin, type WindowId } from "../app/panels/window-layout";
import { AssetWindows } from "./AssetWindows";
import { ASSET_WINDOW_FLAGS, isAssetWindow, keyedPanels, type AssetWindowFlags } from "./asset-windows";
import type { NpcWindows } from "./npc/use-npc-windows";
import type { BakedMap } from "./predict";
import type { WorldAssets } from "./world-assets";

const GameMapWindow = lazy(() => import("../app/panels/map/GameMapWindow"));
const GameSettingsWindow = lazy(() => import("../app/panels/settings/GameSettingsWindow"));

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

export interface GameWindowsProps {
  readonly state: GameWindowsState;
  readonly bake: BakedMap;
  readonly shape: HudMapShape;
  readonly readSelf: () => { readonly x: number; readonly y: number; readonly facingMdeg?: number };
  /** 已发现的地图（世界地图画已知与云雾）；不给按只知道当前图。 */
  readonly readDiscovered?: () => readonly string[];
  readonly readBosses?: () => readonly RegionBossRow[];
  readonly device: DeviceSettingsStore;
  readonly account: AccountSettingsStore;
  /** 改键（UI-SET-002，本机存）；不给时设置页的快捷键列表只读。 */
  readonly keymap?: KeymapStore;
  /** 帮助页的教学列表与重看（P2-B15）。 */
  readonly tutorial?: TutorialHelpSource | null;
  /** 资产会话（真实连接才有；模拟源没有，资产窗口不挂载）。 */
  readonly assets: WorldAssets | null;
  /** 从 NPC 打开的仓库与商店（P2-C14）。 */
  readonly npc: NpcWindows;
  /** 界面埋点（确认框决定等）。 */
  readonly telemetry?: UiTelemetry | undefined;
  /** 进入 HUD 布局编辑（UI-SET-002）：设置窗口先关掉，露出 HUD。 */
  readonly onEditHudLayout?: () => void;
}

const at = (id: WindowId): { x: number; y: number } => windowOrigin(id, { width: window.innerWidth, height: window.innerHeight });

export function GameWindows({ state, bake, shape, readSelf, readDiscovered, readBosses, device, account, keymap, tutorial, assets, npc, telemetry, onEditHudLayout }: GameWindowsProps): ReactElement | null {
  if (state.open.size === 0) return null;
  return (
    <div data-viewport="hud-pc" data-testid="game-windows">
      {/* 不包 WindowStack：它在共享 ui 模块里，世界分包直接引用会把窗口模块拉进首屏；窗口按全局计数置顶。 */}
      <Suspense fallback={null}>
        {state.open.has("map") ? <GameMapWindow bake={bake} shape={shape} readSelf={readSelf} {...(readDiscovered === undefined ? {} : { readDiscovered })} {...(readBosses === undefined ? {} : { readBosses })} initial={at("map")} onClose={() => state.close("map")} /> : null}
        {state.open.has("settings") ? <GameSettingsWindow device={device} account={account} {...(keymap === undefined ? {} : { keymap })} {...(tutorial === undefined || tutorial === null ? {} : { tutorial })} initial={at("settings")} onClose={() => state.close("settings")} {...(onEditHudLayout === undefined ? {} : { onEditHudLayout: () => { state.close("settings"); onEditHudLayout(); } })} /> : null}
        {assets !== null ? <AssetWindows state={state} assets={assets} npc={npc} at={at} telemetry={telemetry} /> : null}
      </Suspense>
    </div>
  );
}
