import { describe, expect, it } from "vitest";
import type { AssetCommand } from "../../gen/shj/v1/asset_pb";
import { AssetOperation } from "../../gen/shj/v1/asset_types_pb";
import { buybackSpec, buySpec, sellSpec, undoSpec } from "./shop-commands";

const ctx = { requestId: "r-1", configHash: "cfg-1", clientBuild: "test" };
const bodyOf = (spec: { build: (c: typeof ctx) => { case: string; value: unknown } }): AssetCommand => spec.build(ctx).value as AssetCommand;

describe("商店命令（价格由服务端视图给，命令带版本与期望价）", () => {
  it("购买：带 shop_id、offer_id、offer_version、数量、币种与 NPC；expected_price 是单价乘数量的整数（bigint，不走浮点）", () => {
    const spec = buySpec({ shopId: "shop_1", offerId: "hp", offerVersion: 3, unitPrice: 4_000_000_000_000n, quantity: 5, currencyId: "spirit_stone", npcEntityId: 77n });
    const cmd = bodyOf(spec);
    expect(spec.key).toBe("shop-buy:hp");
    expect(cmd.operation).toBe(AssetOperation.SHOP_BUY);
    expect(cmd.requestId).toBe("r-1");
    expect(cmd.body.case).toBe("shopBuy");
    expect(cmd.body.value).toMatchObject({ shopId: "shop_1", offerId: "hp", offerVersion: 3, quantity: 5n, expectedPrice: 20_000_000_000_000n, currencyId: "spirit_stone", npcEntityId: 77n });
  });

  it("误购撤销：带原购买命令的 request_id 与 NPC", () => {
    const spec = undoSpec("buy-req-9", 77n);
    const cmd = bodyOf(spec);
    expect(spec.key).toBe("shop-undo:buy-req-9");
    expect(cmd.operation).toBe(AssetOperation.SHOP_BUY_UNDO);
    expect(cmd.body.value).toMatchObject({ purchaseRequestId: "buy-req-9", npcEntityId: 77n });
  });

  it("出售：带所选物品与数量、服务端预览给的合计作 expected_total，并占住这些物品、带期望版本", () => {
    const spec = sellSpec([{ itemId: "eq-1", amount: 1n, version: 5n }, { itemId: "st-1", amount: 12n, version: 2n }], 33n, 77n);
    const cmd = bodyOf(spec);
    expect(cmd.operation).toBe(AssetOperation.SHOP_SELL);
    expect(spec.targetIds).toEqual(["eq-1", "st-1"]);
    expect(cmd.body.value).toMatchObject({ expectedTotal: 33n, npcEntityId: 77n, items: [{ itemId: "eq-1", amount: 1n }, { itemId: "st-1", amount: 12n }] });
    expect(cmd.expectedVersions.map((e) => [e.targetId, e.version])).toEqual([["eq-1", 5n], ["st-1", 2n]]);
  });

  it("回购：带回购条目 ID、服务端给的回购价与币种（条目的 currency_id 原样带回）", () => {
    const spec = buybackSpec("bb-1", 2n, 77n, "spirit_stone");
    const cmd = bodyOf(spec);
    expect(spec.key).toBe("shop-buyback:bb-1");
    expect(cmd.operation).toBe(AssetOperation.SHOP_BUYBACK);
    expect(cmd.body.value).toMatchObject({ buybackEntryId: "bb-1", expectedPrice: 2n, npcEntityId: 77n, currencyId: "spirit_stone" });
  });
});
