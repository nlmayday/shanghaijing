// 游戏页的资产窗口：背包、角色、仓库，接到世界页的资产会话。只挂开关打开且已打开的窗口；
// 每个 Connected 窗口单独懒加载成面板分包。背包“背包已满”里的“去仓库”打开仓库（开关开着时）。
// NPC 商店只从 NPC 交互打开并带商店 ID（总指挥 2026-12-08），NPC 交互还没接，这里不挂商店；“去出售”暂不响应。
import { lazy, useState, type ReactElement } from "react";
import type { WindowId } from "../app/panels/window-layout";
import type { WarehouseKind } from "../app/panels/warehouse/warehouse-model";
import type { GameWindowsState } from "./GameWindows";
import type { WorldAssets } from "./world-assets";

const ConnectedBagWindow = lazy(() => import("../app/panels/bag/ConnectedBagWindow").then((m) => ({ default: m.ConnectedBagWindow })));
const ConnectedCharacterWindow = lazy(() => import("../app/panels/character/ConnectedCharacterWindow").then((m) => ({ default: m.ConnectedCharacterWindow })));
const ConnectedWarehouseWindow = lazy(() => import("../app/panels/warehouse/ConnectedWarehouseWindow").then((m) => ({ default: m.ConnectedWarehouseWindow })));

export interface AssetWindowsProps {
  readonly state: GameWindowsState;
  readonly assets: WorldAssets;
  readonly at: (id: WindowId) => { x: number; y: number };
}

/** 仓库没有系统按钮；NPC 交互接上前只从背包的“去仓库”进。仓库 NPC 暂无，命令带 0，由服务端判定。 */
const NO_NPC = 0n;
/** 出售要去 NPC 商店，商店只从 NPC 交互打开，接上之前不响应。 */
const NO_SELL_ENTRY = (): void => undefined;

export function AssetWindows({ state, assets, at }: AssetWindowsProps): ReactElement {
  const { open, flags } = state;
  const [warehouseKind, setWarehouseKind] = useState<WarehouseKind>("character");
  const shows = (id: "bag" | "character" | "warehouse"): boolean => flags[id] && open.has(id);
  const { session, catalog } = assets;
  return (
    <>
      {shows("bag") ? (
        <ConnectedBagWindow session={session} catalog={catalog} initial={at("bag")} onClose={() => state.close("bag")} onGoWarehouse={() => state.show("warehouse")} onGoSell={NO_SELL_ENTRY} />
      ) : null}
      {shows("character") ? <ConnectedCharacterWindow session={session} identity={assets.identity()} catalog={catalog} initial={at("character")} onClose={() => state.close("character")} /> : null}
      {shows("warehouse") ? (
        <ConnectedWarehouseWindow
          session={session}
          catalog={catalog}
          npcEntityId={NO_NPC}
          kind={warehouseKind}
          onKindChange={setWarehouseKind}
          closedReason={null}
          initial={at("warehouse")}
          onClose={() => state.close("warehouse")}
        />
      ) : null}
    </>
  );
}
