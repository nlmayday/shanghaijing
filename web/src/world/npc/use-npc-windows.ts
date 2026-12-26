// 从 NPC 打开的资产窗口（P2-C14）：记下仓库、商店、区域传送各是从哪个 NPC 打开的（命令带它的实体 ID），
// NPC 离开可见范围、自己倒下或进入战斗时关掉这些窗口。窗口本身的开关仍由 GameWindowsState 管（开关关着时不打开）。
import { useCallback, useState } from "react";
import type { WorldState } from "../../state/world/types";
import type { GameWindowsState } from "../GameWindows";
import { npcWindowsStale, type NpcWindowRequest } from "./npc-route";

export interface NpcShopTarget {
  readonly npcEntityId: bigint;
  readonly shopId: string;
  /** 店主名（窗口标题用）。 */
  readonly npcName: string;
  readonly tab: "buy" | "sell";
  /** NPC 只有出售回购、没有商店：不要商店视图，只开出售与回购。 */
  readonly buybackOnly?: true;
  /** NPC 有商店、没有出售回购：只开购买页。 */
  readonly buyOnly?: true;
}

export interface NpcWindowsContext {
  /** 仓库窗口是从哪个 NPC 打开的；没有为 null。 */
  readonly warehouse: bigint | null;
  readonly shop: NpcShopTarget | null;
  /** 区域传送窗口是从哪个传送 NPC 打开的（P2-C10）；没有为 null。 */
  readonly teleport: bigint | null;
}

export interface NpcWindows {
  readonly context: NpcWindowsContext;
  /** 仓库窗口开着且是从 NPC 打开的（背包“去仓库”据此可用）。 */
  readonly warehouseFromNpc: boolean;
  open(request: NpcWindowRequest): void;
  /** 每次世界状态变化时调用：NPC 离开、自己倒下或进入战斗就关掉从它打开的窗口。 */
  prune(state: WorldState): void;
}

const NONE: NpcWindowsContext = { warehouse: null, shop: null, teleport: null };

export function useNpcWindows(windows: GameWindowsState): NpcWindows {
  const [context, setContext] = useState<NpcWindowsContext>(NONE);
  const { show, close, open: shown } = windows;
  const open = useCallback(
    (request: NpcWindowRequest): void => {
      if (request.window === "warehouse") setContext((c) => ({ ...c, warehouse: request.npcEntityId }));
      else if (request.window === "teleport") setContext((c) => ({ ...c, teleport: request.npcEntityId }));
      else setContext((c) => ({ ...c, shop: { npcEntityId: request.npcEntityId, npcName: request.npcName, shopId: request.shopId, tab: request.tab, ...(request.buybackOnly === true ? { buybackOnly: true as const } : {}), ...(request.buyOnly === true ? { buyOnly: true as const } : {}) } }));
      show(request.window);
    },
    [show],
  );
  const prune = useCallback(
    (state: WorldState): void => {
      const dropWarehouse = context.warehouse !== null && npcWindowsStale(state, context.warehouse);
      const dropShop = context.shop !== null && npcWindowsStale(state, context.shop.npcEntityId);
      const dropTeleport = context.teleport !== null && npcWindowsStale(state, context.teleport);
      if (!dropWarehouse && !dropShop && !dropTeleport) return;
      if (dropWarehouse) close("warehouse");
      if (dropShop) close("shop");
      if (dropTeleport) close("teleport");
      setContext((c) => ({ warehouse: dropWarehouse ? null : c.warehouse, shop: dropShop ? null : c.shop, teleport: dropTeleport ? null : c.teleport }));
    },
    [context, close],
  );
  return { context, warehouseFromNpc: context.warehouse !== null && shown.has("warehouse"), open, prune };
}
