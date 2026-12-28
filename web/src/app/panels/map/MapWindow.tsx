// 地图窗口外壳（P2-C10；UI-MAP-001 世界地图、UI-MAP-002 区域地图两个标签页；UI-MAP-003 传送确认从世界地图的界碑打开）。
// 04_ux/02 §4.6 写区域地图从世界地图进入，所以放在同一个窗口里。只显示服务端视图，传送只报告意图与确认框的决定；
// 地图视图、传送命令与埋点在地图合同落地后接入；从小地图或快捷键打开、导航在世界接线时做。
import { useState, type ReactElement } from "react";
import { tm } from "../../../i18n/map";
import { StateView, Tabs, Window, type WindowProps } from "../../../ui";
import { liveWindowHeight, WINDOW_SIZE } from "../window-layout";
import { MAP_TABS, type MapCommand, type MapTab, type RegionMapView, type TeleportBlock, type TeleportOffer, type WorldMapView } from "./map-model";
import { RegionMapTab } from "./RegionMapTab";
import { TeleportConfirm, type ConfirmDecision } from "./TeleportConfirm";
import { WorldMapTab } from "./WorldMapTab";
import "./map.css";

const SIZE = WINDOW_SIZE.map;

/** 加载、错误、禁用时窗口的最小高度（设计单位）。 */
const STATUS_MIN_HEIGHT_U = 200;

export interface MapWindowProps {
  readonly phase: "loading" | "ready" | "error" | "disabled";
  readonly world: WorldMapView;
  /** 当前所在区域的地图；不在任何区域地图里（如加载迁移中）为空。 */
  readonly region: RegionMapView | null;
  /** 角色当前的常规传送禁止状态（服务端给出）。 */
  readonly teleportBlock: TeleportBlock | null;
  /** 当前这笔传送命令的状态（调用方按服务端结果给出）。 */
  readonly teleport: MapCommand;
  readonly errorText?: string;
  readonly disabledReason?: string;
  readonly onRetry?: () => void;
  readonly initial: WindowProps["initial"];
  readonly inline?: boolean;
  readonly initialTab?: MapTab;
  readonly onClose: () => void;
  readonly onTeleport: (campId: string, requestId: string) => void;
  /** 传送确认框的决定，调用方据此发 `ui.confirm.decided`。 */
  readonly onDecision: (decision: ConfirmDecision) => void;
}

export function MapWindow(props: MapWindowProps): ReactElement {
  const base = { title: tm("loc.ui.map.title"), initial: props.initial, widthU: SIZE.w, inline: props.inline ?? false, onClose: props.onClose } as const;
  // 就绪时按地图尺寸定高（切换世界、区域两页不跳动）；加载、错误、禁用只有一句说明，按内容定高，不留大片空白。
  // 高度不超过当前视口里技能栏上方的空间（1280×720 下矮于规格，内容在窗口里滚动；总指挥 2026-12-28）。
  const height = liveWindowHeight("map", props.inline ?? false);
  const common = { ...base, minHeightU: STATUS_MIN_HEIGHT_U, maxHeightU: height } as const;
  const retry = props.onRetry === undefined ? {} : { onRetry: props.onRetry };
  if (props.phase === "error") return <Window {...common} view="error" errorText={props.errorText ?? ""} {...retry} />;
  if (props.phase === "disabled") return <Window {...common} view="disabled" disabledReason={props.disabledReason ?? ""} />;
  if (props.phase === "loading") return <Window {...common} view="loading" />;
  return (
    <Window {...base} heightU={height} view="ready">
      <MapBody {...props} />
    </Window>
  );
}

function MapBody(props: MapWindowProps): ReactElement {
  const [tab, setTab] = useState<MapTab>(props.initialTab ?? "world");
  const [offer, setOffer] = useState<TeleportOffer | null>(null);
  const tabs = MAP_TABS.map((id) => ({ id, label: tm(`loc.ui.map.tab.${id}`) }));
  const change = (id: string): void => setTab(MAP_TABS.find((x) => x === id) ?? "world");
  return (
    <div className="map" data-testid="map-tabs">
      <Tabs view="ready" variant="window" tabs={tabs} activeId={tab} onChange={change}>
        <div className="map__page">
          {tab === "world" ? <WorldPage world={props.world} onPick={setOffer} /> : <RegionPage region={props.region} />}
        </div>
      </Tabs>
      {offer === null ? null : (
        <TeleportConfirm
          offer={offer}
          block={props.teleportBlock}
          command={props.teleport}
          inline={props.inline ?? false}
          onDecision={props.onDecision}
          onConfirm={props.onTeleport}
          onCancel={() => setOffer(null)}
        />
      )}
    </div>
  );
}

function WorldPage({ world, onPick }: { readonly world: WorldMapView; readonly onPick: (offer: TeleportOffer) => void }): ReactElement {
  if (world.regions.length === 0) return <StateView state={{ view: "empty", emptyText: tm("loc.ui.map.world.empty") }} />;
  return <WorldMapTab world={world} onPickTeleport={onPick} />;
}

function RegionPage({ region }: { readonly region: RegionMapView | null }): ReactElement {
  if (region === null) return <StateView state={{ view: "empty", emptyText: tm("loc.ui.map.region.empty") }} />;
  return <RegionMapTab region={region} />;
}
