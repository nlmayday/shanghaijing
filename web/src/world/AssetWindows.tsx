// 游戏页的资产窗口：背包、角色、仓库、商店、区域传送，接到世界页的资产会话。只挂开关打开且已打开的窗口；
// 每个 Connected 窗口单独懒加载成面板分包。仓库与商店只从 NPC 交互打开（P2-C14），命令带打开它的 NPC 的实体 ID；
// 商店带商店 ID 与页签（出售走商店的出售页），区域传送带传送 NPC。背包“去仓库”只有仓库已从 NPC 打开时可用，否则禁用并说明去 NPC 处存取。
// “去出售”同理：之前从商店 NPC 打开过（且这家能出售）就按出售页重开它，否则禁用并说明去商店 NPC 处（P2-C03）。
import type { UiTelemetry } from "../telemetry/ui-events";
import { hasCopy, lookupCopy } from "../i18n";
import { lazy, useEffect, useState, useSyncExternalStore, type ReactElement } from "react";
import type { WindowId } from "../app/panels/window-layout";
import type { WarehouseKind } from "../app/panels/warehouse/warehouse-model";
import type { GameWindowsState } from "./GameWindows";
import { goSellRequest } from "./npc/npc-route";
import type { NpcWindows } from "./npc/use-npc-windows";
import type { WorldAssets } from "./world-assets";

const ConnectedBagWindow = lazy(() => import("../app/panels/bag/ConnectedBagWindow").then((m) => ({ default: m.ConnectedBagWindow })));
const ConnectedCharacterWindow = lazy(() => import("../app/panels/character/ConnectedCharacterWindow").then((m) => ({ default: m.ConnectedCharacterWindow })));
const ConnectedWarehouseWindow = lazy(() => import("../app/panels/warehouse/ConnectedWarehouseWindow").then((m) => ({ default: m.ConnectedWarehouseWindow })));
const ConnectedShopWindow = lazy(() => import("../app/panels/shop/ConnectedShopWindow").then((m) => ({ default: m.ConnectedShopWindow })));
const ConnectedRealmWindow = lazy(() => import("../app/panels/realm/ConnectedRealmWindow").then((m) => ({ default: m.ConnectedRealmWindow })));
const ConnectedQuestWindow = lazy(() => import("../app/panels/quest/ConnectedQuestWindow").then((m) => ({ default: m.ConnectedQuestWindow })));
const ConnectedTeleportWindow = lazy(() => import("../app/panels/map/ConnectedTeleportWindow").then((m) => ({ default: m.ConnectedTeleportWindow })));

export interface AssetWindowsProps {
  readonly state: GameWindowsState;
  readonly assets: WorldAssets;
  /** 从 NPC 打开的仓库与商店（P2-C14）。 */
  readonly npc: Pick<NpcWindows, "context" | "warehouseFromNpc" | "open">;
  readonly at: (id: WindowId) => { x: number; y: number };
  /** 界面埋点（确认框决定等）。 */
  readonly telemetry?: UiTelemetry | undefined;
}

/** 仓库窗口没有从 NPC 打开时（不应出现）命令带 0，由服务端判定为不在 NPC 处。 */
const NO_NPC = 0n;

export function AssetWindows({ state, assets, npc, at, telemetry }: AssetWindowsProps): ReactElement {
  const { open, flags } = state;
  const [warehouseKind, setWarehouseKind] = useState<WarehouseKind>("character");
  const shows = (id: "bag" | "character" | "warehouse" | "shop" | "teleport" | "realm" | "quest"): boolean => flags[id] && open.has(id);
  const { session, catalog } = assets;
  // 背包“只看能穿的”按自己当前境界节点（ISS-357），随自己状态更新。
  const identity = useSyncExternalStore(assets.subscribeIdentity, assets.identity);
  const shop = npc.context.shop;
  const teleportNpc = npc.context.teleport;
  const sellAt = goSellRequest(shop);
  return (
    <>
      {/* 仓库或商店开着时背包停靠在它右侧（窗口规格 7，由仓库或商店窗口画）；原本开着的背包在它关上后照旧显示。 */}
      {shows("bag") && !shows("warehouse") && !(shows("shop") && shop !== null) ? (
        <ConnectedBagWindow
          session={session}
          catalog={catalog}
          cooldownOf={assets.cooldownOf}
          compare={assets.compare}
          newMark={assets.newMark}
          initial={at("bag")}
          selfNode={identity.realmNode}
          onClose={() => state.close("bag")}
          onGoWarehouse={() => state.show("warehouse")}
          goWarehouseBlocked={!npc.warehouseFromNpc}
          onGoSell={() => {
            if (sellAt !== null) npc.open(sellAt);
          }}
          goSellBlocked={sellAt === null}
          onInspect={telemetry === undefined ? undefined : (instanceId) => telemetry.emit({ name: "asset.instance.inspected", instance_id: instanceId, entry_screen: "UI-BAG-001" })}
        />
      ) : null}
      {shows("character") ? <LiveCharacterWindow assets={assets} initial={at("character")} onClose={() => state.close("character")} telemetry={telemetry} /> : null}
      {shows("warehouse") ? (
        <ConnectedWarehouseWindow
          session={session}
          catalog={catalog}
          npcEntityId={npc.context.warehouse ?? NO_NPC}
          kind={warehouseKind}
          onKindChange={setWarehouseKind}
          closedReason={null}
          initial={at("warehouse")}
          onClose={() => state.close("warehouse")}
        />
      ) : null}
      {shows("shop") && shop !== null ? (
        <ConnectedShopWindow
          key={`${shop.npcEntityId}:${shop.shopId}:${shop.tab}`}
          session={session}
          store={assets.shop}
          catalog={catalog}
          shopId={shop.shopId}
          {...(shop.buybackOnly === true ? { buybackOnly: true } : {})}
          {...(shop.buyOnly === true ? { buyOnly: true } : {})}
          npcEntityId={shop.npcEntityId}
          npcName={shop.npcName}
          initialTab={shop.tab}
          nowMs={Date.now()}
          closedReason={null}
          initial={at("shop")}
          onClose={() => state.close("shop")}
        />
      ) : null}
      {shows("realm") ? <LiveRealmWindow assets={assets} initial={at("realm")} onClose={() => state.close("realm")} telemetry={telemetry} /> : null}
      {shows("quest") ? <LiveQuestWindow assets={assets} initial={at("quest")} onClose={() => state.close("quest")} /> : null}
      {shows("teleport") && teleportNpc !== null ? (
        <ConnectedTeleportWindow key={String(teleportNpc)} session={session} store={assets.teleport} npcEntityId={teleportNpc} initial={at("teleport")} onClose={() => state.close("teleport")} telemetry={telemetry} />
      ) : null}
    </>
  );
}

/** 角色窗口跟着自己状态刷新：穿脱后服务端同 tick 推 AttributesSync，属性栏随之更新。 */
function LiveCharacterWindow({ assets, initial, onClose, telemetry }: { readonly assets: WorldAssets; readonly initial: ReturnType<AssetWindowsProps["at"]>; readonly onClose: () => void; readonly telemetry: UiTelemetry | undefined }): ReactElement {
  const identity = useSyncExternalStore(assets.subscribeIdentity, assets.identity);
  const detail = useSyncExternalStore(assets.attrDetail.subscribe, assets.attrDetail.get);
  // UI-CHAR-002：窗口开着时订阅属性明细，关掉退订。
  useEffect(() => {
    assets.attrDetail.open();
    return () => assets.attrDetail.close();
  }, [assets.attrDetail]);
  return <ConnectedCharacterWindow session={assets.session} identity={identity} detail={detail.view} catalog={assets.catalog} initial={initial} onClose={onClose} telemetry={telemetry} />;
}

const skillName = (id: string): string => {
  const key = `loc.skill.${id}.name`;
  return hasCopy(key) ? lookupCopy(key) : id;
};
const attrLabel = (id: string): string => {
  const key = `loc.ui.char.attr.${id}`;
  return hasCopy(key) ? lookupCopy(key) : id;
};

/** 境界窗口跟着自己状态刷新：修为、节点与提升提示随世界推送更新；属性面板用于提升前后对比。 */
function LiveRealmWindow({ assets, initial, onClose, telemetry }: { readonly assets: WorldAssets; readonly initial: ReturnType<AssetWindowsProps["at"]>; readonly onClose: () => void; readonly telemetry: UiTelemetry | undefined }): ReactElement {
  const live = useSyncExternalStore(assets.subscribeIdentity, assets.realmLive);
  const identity = useSyncExternalStore(assets.subscribeIdentity, assets.identity);
  return <ConnectedRealmWindow session={assets.session} live={live} attrs={identity.attrs} skillName={skillName} attrLabel={attrLabel} initial={initial} onClose={onClose} telemetry={telemetry} />;
}

/** 任务窗口跟着自己状态刷新：任务列表随世界推送更新。 */
function LiveQuestWindow({ assets, initial, onClose }: { readonly assets: WorldAssets; readonly initial: ReturnType<AssetWindowsProps["at"]>; readonly onClose: () => void }): ReactElement {
  const live = useSyncExternalStore(assets.subscribeIdentity, assets.questLive);
  return <ConnectedQuestWindow session={assets.session} log={live.log} pins={live.pins} initial={initial} onClose={onClose} />;
}
