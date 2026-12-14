// 商店命令描述（P2-C07，24 §8、§9）：只写意图与客户端看到的版本和价格；request_id、配置哈希由会话填。
// expected_price / expected_total 取自服务端视图或预览；购买的总价按协议约定是单价乘数量（整数乘法，bigint）。
import { create } from "@bufbuild/protobuf";
import { ExpectedVersionSchema } from "../../gen/shj/v1/asset_pb";
import { ShopBuybackSchema, ShopBuySchema, ShopBuyUndoSchema, ShopSellSchema } from "../../gen/shj/v1/asset_commands_pb";
import { AssetOperation, ItemAmountSchema } from "../../gen/shj/v1/asset_types_pb";
import { assetCommandSpec, type AssetCommandSpec } from "./command";
import type { ItemRef } from "./inventory-commands";

export interface BuyIntent {
  readonly shopId: string;
  readonly offerId: string;
  /** 客户端看到的商品版本（ShopOffer.offer_version）。 */
  readonly offerVersion: number;
  /** 客户端看到的单价（ShopOffer.unit_price）。 */
  readonly unitPrice: bigint;
  readonly quantity: number;
  readonly currencyId: string;
  readonly npcEntityId: bigint;
}

export function buySpec(i: BuyIntent): AssetCommandSpec {
  const quantity = BigInt(i.quantity);
  const body = {
    case: "shopBuy",
    value: create(ShopBuySchema, { shopId: i.shopId, offerId: i.offerId, offerVersion: i.offerVersion, quantity, expectedPrice: i.unitPrice * quantity, currencyId: i.currencyId, npcEntityId: i.npcEntityId }),
  } as const;
  return assetCommandSpec(`shop-buy:${i.offerId}`, AssetOperation.SHOP_BUY, [], body);
}

export function undoSpec(purchaseRequestId: string, npcEntityId: bigint): AssetCommandSpec {
  const body = { case: "shopBuyUndo", value: create(ShopBuyUndoSchema, { purchaseRequestId, npcEntityId }) } as const;
  return assetCommandSpec(`shop-undo:${purchaseRequestId}`, AssetOperation.SHOP_BUY_UNDO, [], body);
}

/** 出售：items 是整堆或整件；expectedTotal 取服务端出售预览的 total。 */
export function sellSpec(items: readonly ItemRef[], expectedTotal: bigint, npcEntityId: bigint): AssetCommandSpec {
  const amounts = items.map((i) => create(ItemAmountSchema, { itemId: i.itemId, amount: i.amount }));
  const body = { case: "shopSell", value: create(ShopSellSchema, { items: amounts, expectedTotal, npcEntityId }) } as const;
  const expected = items.map((i) => create(ExpectedVersionSchema, { targetId: i.itemId, version: i.version }));
  return assetCommandSpec("shop-sell", AssetOperation.SHOP_SELL, items.map((i) => i.itemId), body, expected);
}

/** 回购：currencyId 是回购条目的 currency_id，原样带回（服务端据此预留回购价）。 */
export function buybackSpec(entryId: string, expectedPrice: bigint, npcEntityId: bigint, currencyId: string): AssetCommandSpec {
  const body = { case: "shopBuyback", value: create(ShopBuybackSchema, { buybackEntryId: entryId, expectedPrice, npcEntityId, currencyId }) } as const;
  return assetCommandSpec(`shop-buyback:${entryId}`, AssetOperation.SHOP_BUYBACK, [], body);
}
