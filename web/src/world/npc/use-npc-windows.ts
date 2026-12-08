// 从 NPC 打开的资产窗口（P2-C14）：记下仓库与商店各是从哪个 NPC 打开的（命令带它的实体 ID），
// NPC 离开可见范围或自己倒下时关掉这些窗口。窗口本身的开关仍由 GameWindowsState 管（开关关着时不打开）。
import { useCallback, useState } from "react";
import type { WorldState } from "../../state/world/types";
import type { GameWindowsState } from "../GameWindows";
import { npcWindowsStale, type NpcWindowRequest } from "./npc-route";

export interface NpcShopTarget {
  readonly npcEntityId: bigint;
  readonly shopId: string;
  readonly tab: "buy" | "sell";
}

export interface NpcWindowsContext {
  /** 仓库窗口是从哪个 NPC 打开的；没有为 null。 */
  readonly warehouse: bigint | null;
  readonly shop: NpcShopTarget | null;
}

export interface NpcWindows {
  readonly context: NpcWindowsContext;
  /** 仓库窗口开着且是从 NPC 打开的（背包“去仓库”据此可用）。 */
  readonly warehouseFromNpc: boolean;
  open(request: NpcWindowRequest): void;
  /** 每次世界状态变化时调用：NPC 离开或自己倒下就关掉从它打开的窗口。 */
  prune(state: WorldState): void;
}

const NONE: NpcWindowsContext = { warehouse: null, shop: null };

export function useNpcWindows(windows: GameWindowsState): NpcWindows {
  const [context, setContext] = useState<NpcWindowsContext>(NONE);
  const { show, close, open: shown } = windows;
  const open = useCallback(
    (request: NpcWindowRequest): void => {
      if (request.window === "warehouse") setContext((c) => ({ ...c, warehouse: request.npcEntityId }));
      else setContext((c) => ({ ...c, shop: { npcEntityId: request.npcEntityId, shopId: request.shopId, tab: request.tab } }));
      show(request.window);
    },
    [show],
  );
  const prune = useCallback(
    (state: WorldState): void => {
      const dropWarehouse = context.warehouse !== null && npcWindowsStale(state, context.warehouse);
      const dropShop = context.shop !== null && npcWindowsStale(state, context.shop.npcEntityId);
      if (!dropWarehouse && !dropShop) return;
      if (dropWarehouse) close("warehouse");
      if (dropShop) close("shop");
      setContext((c) => ({ warehouse: dropWarehouse ? null : c.warehouse, shop: dropShop ? null : c.shop }));
    },
    [context, close],
  );
  return { context, warehouseFromNpc: context.warehouse !== null && shown.has("warehouse"), open, prune };
}
