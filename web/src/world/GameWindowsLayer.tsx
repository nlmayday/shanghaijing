// 游戏页的系统窗口层（P2-C10/C11）：有窗口打开时才加载（世界包减重，2026-12-26）。窗口各自懒加载成面板分包；
// 窗口层与 HUD 同一套单位缩放（data-viewport="hud-pc"），默认落点取 window-layout。开关状态见 GameWindows.tsx。
import type { ServerMapSource } from "../app/panels/map/GameMapWindow";
import { lazy, Suspense, useEffect, useState, type ReactElement } from "react";
import type { UiTelemetry } from "../telemetry/ui-events";
import type { RegionBossRow } from "../app/panels/map/map-model";
import type { KeymapStore } from "../app/keymap/keymap-store";
import type { TutorialHelpSource } from "../app/panels/settings/GameSettingsWindow";
import type { HudMapShape } from "../app/panels/hud/hud-types";
import type { AccountSettingsStore } from "../app/panels/settings/server-account-settings";
import type { DeviceSettingsStore } from "../app/panels/settings/settings-store";
import { windowOrigin, type WindowId } from "../app/panels/window-layout";
import { AssetWindows } from "./AssetWindows";
import type { GameWindowsState } from "./GameWindows";
import type { NpcWindows } from "./npc/use-npc-windows";
import type { BakedMap } from "./predict";
import type { WorldAssets } from "./world-assets";

const GameMapWindow = lazy(() => import("../app/panels/map/GameMapWindow"));
const GameSettingsWindow = lazy(() => import("../app/panels/settings/GameSettingsWindow"));

export interface GameWindowsProps {
  readonly state: GameWindowsState;
  readonly bake: BakedMap;
  readonly shape: HudMapShape;
  readonly readSelf: () => { readonly x: number; readonly y: number; readonly facingMdeg?: number };
  /** 已发现的地图（世界地图画已知与云雾）；不给按只知道当前图。 */
  readonly readDiscovered?: () => readonly string[];
  readonly readBosses?: () => readonly RegionBossRow[];
  /** 服务端地图视图与视野里的界碑（P2-S07h）；不给按烘焙数据画。 */
  readonly readMapView?: () => ServerMapSource | null;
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

/** 浏览器窗口尺寸变了就重画一次：默认落点按新视口重算，没拖过的窗口跟着挪（总指挥 2026-12-28：1280 下不压小地图按钮列）。 */
function useViewResize(): void {
  const [, setTick] = useState(0);
  useEffect(() => {
    const onResize = (): void => setTick((n) => n + 1);
    window.addEventListener("resize", onResize);
    return () => window.removeEventListener("resize", onResize);
  }, []);
}

export default function GameWindowsLayer({ state, bake, shape, readSelf, readDiscovered, readBosses, readMapView, device, account, keymap, tutorial, assets, npc, telemetry, onEditHudLayout }: GameWindowsProps): ReactElement | null {
  useViewResize();
  if (state.open.size === 0) return null;
  return (
    <div data-viewport="hud-pc" data-testid="game-windows">
      {/* 不包 WindowStack：它在共享 ui 模块里，世界分包直接引用会把窗口模块拉进首屏；窗口按全局计数置顶。 */}
      <Suspense fallback={null}>
        {state.open.has("map") ? <GameMapWindow bake={bake} shape={shape} readSelf={readSelf} {...(readDiscovered === undefined ? {} : { readDiscovered })} {...(readBosses === undefined ? {} : { readBosses })} {...(readMapView === undefined ? {} : { readMapView })} initial={at("map")} onClose={() => state.close("map")} /> : null}
        {state.open.has("settings") ? <GameSettingsWindow device={device} account={account} {...(keymap === undefined ? {} : { keymap })} {...(tutorial === undefined || tutorial === null ? {} : { tutorial })} initial={at("settings")} onClose={() => state.close("settings")} {...(onEditHudLayout === undefined ? {} : { onEditHudLayout: () => { state.close("settings"); onEditHudLayout(); } })} /> : null}
        {assets !== null ? <AssetWindows state={state} assets={assets} npc={npc} at={at} telemetry={telemetry} /> : null}
      </Suspense>
    </div>
  );
}
