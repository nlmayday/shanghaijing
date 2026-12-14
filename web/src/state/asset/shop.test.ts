import { create } from "@bufbuild/protobuf";
import { describe, expect, it } from "vitest";
import { ShopSellPreviewSchema } from "../../gen/shj/v1/asset_pb";
import { ShopViewSchema } from "../../gen/shj/v1/asset_views_pb";
import { ErrorCode, ErrorReplySchema } from "../../gen/shj/v1/errors_pb";
import { createShopStore, sellKey } from "./shop";
import { createFakeAssetNet } from "./testing/fake-net";

const amounts = (...pairs: [string, bigint][]) => pairs.map(([itemId, amount]) => ({ itemId, amount }));

describe("商店视图与出售预览（服务端下发，客户端只存）", () => {
  it("请求商店视图发 shopViewRequest（带 shop_id 与 NPC）；回复按信封请求 ID 对上，换成新视图", () => {
    const net = createFakeAssetNet();
    const store = createShopStore(net);
    expect(store.get().view).toBeNull();
    store.requestView("shop_1", 77n);
    const sent = net.sentOf("shopViewRequest");
    expect(sent[0]?.payload.value).toMatchObject({ shopId: "shop_1", npcEntityId: 77n });
    net.deliver({ case: "shopView", value: create(ShopViewSchema, { shopId: "shop_1", configHash: "c1" }) }, sent[0]?.requestId);
    expect(store.get().view?.configHash).toBe("c1");
    // 再取一次，旧视图保留到新视图到达。
    store.requestView("shop_1", 77n);
    expect(store.get().view?.configHash).toBe("c1");
    net.deliver({ case: "shopView", value: create(ShopViewSchema, { shopId: "shop_1", configHash: "c2" }) }, net.sentOf("shopViewRequest")[1]?.requestId);
    expect(store.get().view?.configHash).toBe("c2");
  });

  it("商店视图请求失败（ErrorReply 或超时未知）：标为失败，旧视图仍保留", () => {
    const net = createFakeAssetNet();
    const store = createShopStore(net);
    store.requestView("shop_1", 77n);
    const id = net.sentOf("shopViewRequest")[0]?.requestId ?? "";
    net.deliver({ case: "error", value: create(ErrorReplySchema, { code: ErrorCode.UNAVAILABLE }) }, id);
    expect(store.get().failed).toBe(true);
    store.requestView("shop_1", 77n);
    expect(store.get().failed).toBe(false);
    net.issue({ kind: "unknown", requestId: net.sentOf("shopViewRequest")[1]?.requestId ?? "" } as never);
    expect(store.get().failed).toBe(true);
  });

  it("出售预览：按所选物品与数量分别保存，同一批只请求一次，回复里的合计与挤掉条数原样保存", () => {
    const net = createFakeAssetNet();
    const store = createShopStore(net);
    const items = amounts(["b", 2n], ["a", 1n]);
    const key = store.previewSell(items, 77n);
    expect(key).toBe(sellKey(items));
    expect(sellKey(amounts(["a", 1n], ["b", 2n]))).toBe(key);
    expect(store.previewSell(amounts(["a", 1n], ["b", 2n]), 77n)).toBe(key);
    expect(net.sentOf("shopSellPreviewRequest")).toHaveLength(1);
    expect(net.sentOf("shopSellPreviewRequest")[0]?.payload.value).toMatchObject({ npcEntityId: 77n });
    net.deliver({ case: "shopSellPreview", value: create(ShopSellPreviewSchema, { total: 9n, evictCount: 2 }) }, net.sentOf("shopSellPreviewRequest")[0]?.requestId);
    expect(store.get().previews.get(key)).toMatchObject({ total: 9n, evictCount: 2 });
  });

  // 总指挥 2026-12-02：预览失败不能停在“正在核对”——记下原因，可以重试。
  it("出售预览失败（ErrorReply 或超时未知）：记下这一批的错误码；重试会重新发并清掉错误", () => {
    const net = createFakeAssetNet();
    const store = createShopStore(net);
    const items = amounts(["a", 1n]);
    const key = store.previewSell(items, 77n);
    net.deliver({ case: "error", value: create(ErrorReplySchema, { code: ErrorCode.WORLD_NPC_OUT_OF_RANGE }) }, net.sentOf("shopSellPreviewRequest")[0]?.requestId);
    expect(store.get().previewErrors.get(key)).toBe(ErrorCode.WORLD_NPC_OUT_OF_RANGE);
    store.retryPreview(items, 77n);
    expect(net.sentOf("shopSellPreviewRequest")).toHaveLength(2);
    expect(store.get().previewErrors.has(key)).toBe(false);
    net.issue({ kind: "unknown", requestId: net.sentOf("shopSellPreviewRequest")[1]?.requestId ?? "" } as never);
    expect(store.get().previewErrors.get(key)).toBe(ErrorCode.UNAVAILABLE);
  });

  it("清掉预览后再请求同一批会重新向服务端要（出售成功后旧预览作废）", () => {
    const net = createFakeAssetNet();
    const store = createShopStore(net);
    const key = store.previewSell(amounts(["a", 1n]), 77n);
    net.deliver({ case: "shopSellPreview", value: create(ShopSellPreviewSchema, { total: 1n }) }, net.sentOf("shopSellPreviewRequest")[0]?.requestId);
    store.clearPreviews();
    expect(store.get().previews.has(key)).toBe(false);
    store.previewSell(amounts(["a", 1n]), 77n);
    expect(net.sentOf("shopSellPreviewRequest")).toHaveLength(2);
  });
});
