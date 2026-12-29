// 从 NPC 菜单选服务（P2-C14）：选中的服务打开哪个资产窗口、带哪个 NPC 与商店 ID。纯函数。
// 需要 NPC 的资产命令都带菜单里 NPC 的实体 ID，由服务端做距离与状态检查（不在距离内回 WORLD_NPC_OUT_OF_RANGE）。
// 出售走出售回购服务（BUYBACK）：打开商店窗口的出售页；商店窗口要商店 ID——同一 NPC 有商店（SHOP）时用那个商店的 ID
// （出售价与回购列表随商店视图下发）；没有商店时不带商店 ID、标 buybackOnly：服务端只认 SHOP 服务要商店视图，
// 没有就回 WORLD_NPC_OUT_OF_RANGE（后端 2026-12-25），窗口只开出售与回购，回购列表取资产视图。
import { LifeState } from "../../gen/shj/v1/world_combat_pb";
import { NpcServiceType, type NpcServiceMenu } from "../../gen/shj/v1/world_npc_pb";
import type { NpcMenuRow } from "../../app/panels/npc/npc-menu-model";
import type { PositionMm, WorldState } from "../../state/world/types";
import type { AssetWindowFlags } from "../asset-windows";
import { npcName } from "../../i18n/npc";

/** 所选服务的服务距离（毫米，ISS-373）：走出它就关窗口；服务端没给（0）时不带。 */
interface ServiceRange {
  readonly distanceMm?: number;
}

export type NpcWindowRequest = ServiceRange &
  (
    | { readonly window: "warehouse"; readonly npcEntityId: bigint }
    | { readonly window: "shop"; readonly npcEntityId: bigint; readonly npcName: string; readonly shopId: string; readonly tab: "buy" | "sell"; readonly buybackOnly?: true; readonly buyOnly?: true }
    | { readonly window: "teleport"; readonly npcEntityId: bigint }
  );

/** 客户端现在能打开哪类服务：仓库看仓库开关，商店与出售回购看商店开关，传送看传送开关；其余服务的窗口还没有。 */
export function clientSupports(flags: AssetWindowFlags): (type: NpcServiceType) => boolean {
  return (type) => {
    if (type === NpcServiceType.WAREHOUSE) return flags.warehouse;
    if (type === NpcServiceType.SHOP || type === NpcServiceType.BUYBACK) return flags.shop;
    if (type === NpcServiceType.TRANSPORT) return flags.teleport;
    return false;
  };
}

/** 选中一行要打开的窗口；不可用的行为 null。带上这一行服务自己的服务距离。 */
export function routeService(row: NpcMenuRow, menu: NpcServiceMenu): NpcWindowRequest | null {
  const request = windowFor(row, menu);
  const distanceMm = menu.services.find((s) => s.serviceId === row.serviceId)?.distanceMm ?? 0;
  return request === null || distanceMm <= 0 ? request : { ...request, distanceMm };
}

function windowFor(row: NpcMenuRow, menu: NpcServiceMenu): NpcWindowRequest | null {
  if (row.state !== "open") return null;
  const npcEntityId = menu.npcEntityId;
  switch (row.type) {
    case NpcServiceType.WAREHOUSE:
      return { window: "warehouse", npcEntityId };
    case NpcServiceType.SHOP: {
      // 收购只在有出售回购服务（BUYBACK）的 NPC 处（服务端出售预览与出售都按它检查）；没有就只开购买页。
      const buys = menu.services.some((s) => s.type === NpcServiceType.BUYBACK);
      const base = { window: "shop", npcEntityId, npcName: npcName(menu.npcId), shopId: row.serviceId, tab: "buy" } as const;
      return buys ? base : { ...base, buyOnly: true };
    }
    case NpcServiceType.TRANSPORT:
      return { window: "teleport", npcEntityId };
    case NpcServiceType.BUYBACK: {
      const shop = menu.services.find((s) => s.type === NpcServiceType.SHOP);
      const name = npcName(menu.npcId);
      return shop === undefined ? { window: "shop", npcEntityId, npcName: name, shopId: "", tab: "sell", buybackOnly: true } : { window: "shop", npcEntityId, npcName: name, shopId: shop.serviceId, tab: "sell" };
    }
    default:
      return null;
  }
}

/**
 * 从 NPC 打开的窗口该关了：NPC 离开可见范围、自己倒下，或自己进入战斗（仓库、商店、区域传送的服务条件都有 OUT_OF_COMBAT，P2-C05），
 * 或自己（self，本地预测位置）离 NPC 超过服务距离（ISS-373；distanceMm 为 0 或拿不到位置时不按距离判）。
 */
export function npcWindowsStale(state: WorldState, npcEntityId: bigint, self: PositionMm | null = null, distanceMm = 0): boolean {
  const npc = state.entities.get(npcEntityId);
  if (npc === undefined) return true;
  if (state.self !== null && (state.self.lifeState !== LifeState.ALIVE || state.self.inCombat)) return true;
  return self !== null && distanceMm > 0 && Math.hypot(self.xMm - npc.position.xMm, self.yMm - npc.position.yMm) > distanceMm;
}

type ShopRequest = Extract<NpcWindowRequest, { window: "shop" }>;

/**
 * 背包“去出售”（P2-C03）：之前从商店 NPC 打开过、这家能出售，就按出售页重开它（距离由服务端判，NPC 离开视野时打开记录已被清掉）；
 * 没打开过或这家只能购买返回 null（按钮禁用并说明去商店 NPC 处）。
 */
export function goSellRequest(shop: Omit<ShopRequest, "window"> | null): ShopRequest | null {
  if (shop === null || shop.buyOnly === true) return null;
  return { ...shop, window: "shop", tab: "sell" };
}
