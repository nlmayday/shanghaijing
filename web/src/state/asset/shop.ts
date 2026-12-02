// 商店视图与出售预览（P2-C07，S07 asset_views.proto）：向服务端请求、按信封请求 ID 收回复，只存服务端的值。
// 价格、限购、出售合计、将挤掉的回购条数都不在客户端算。
import { create } from "@bufbuild/protobuf";
import { ItemAmountSchema, type ItemAmount } from "../../gen/shj/v1/asset_types_pb";
import { ShopSellPreviewRequestSchema, ShopViewRequestSchema, type ShopSellPreview, type ShopView } from "../../gen/shj/v1/asset_views_pb";
import type { AssetNet } from "./session";

export interface ShopState {
  readonly view: ShopView | null;
  /** 最近一次取商店视图失败（旧视图仍保留）。 */
  readonly failed: boolean;
  /** 出售预览，按 sellKey。 */
  readonly previews: ReadonlyMap<string, ShopSellPreview>;
}

type AmountLike = Pick<ItemAmount, "itemId" | "amount">;

export interface ShopStore {
  get(): ShopState;
  subscribe(listener: () => void): () => void;
  /** 打开商店、购买或出售成功后刷新时请求；回复到达前旧视图保留。 */
  requestView(shopId: string, npcEntityId: bigint): void;
  /** 请求所选物品的出售预览，返回它的键；同一批已请求过就不再发。 */
  previewSell(items: readonly AmountLike[], npcEntityId: bigint): string;
  /** 出售成功后旧预览作废。 */
  clearPreviews(): void;
  dispose(): void;
}

/** 一批所选物品的键（不看顺序）。 */
export const sellKey = (items: readonly AmountLike[]): string =>
  items
    .map((i) => `${i.itemId}x${i.amount}`)
    .sort()
    .join(",");

export function createShopStore(net: AssetNet): ShopStore {
  let state: ShopState = { view: null, failed: false, previews: new Map() };
  const viewRequests = new Set<string>();
  const previewRequests = new Map<string, string>();
  const requested = new Set<string>();
  const listeners = new Set<() => void>();
  const set = (next: Partial<ShopState>): void => {
    state = { ...state, ...next };
    listeners.forEach((fn) => fn());
  };
  const offDown = net.subscribeDownlink(({ envelope, requestId }) => {
    const payload = envelope.payload;
    if (viewRequests.has(requestId)) {
      if (payload.case === "shopView") {
        viewRequests.delete(requestId);
        set({ view: payload.value, failed: false });
      } else if (payload.case === "error") {
        viewRequests.delete(requestId);
        set({ failed: true });
      }
      return;
    }
    const key = previewRequests.get(requestId);
    if (key === undefined) return;
    if (payload.case === "shopSellPreview") {
      previewRequests.delete(requestId);
      set({ previews: new Map(state.previews).set(key, payload.value) });
    } else if (payload.case === "error") {
      previewRequests.delete(requestId);
      requested.delete(key);
    }
  });
  const offIssue = net.subscribeIssues((issue) => {
    if (viewRequests.delete(issue.requestId)) set({ failed: true });
    const key = previewRequests.get(issue.requestId);
    if (key !== undefined) {
      previewRequests.delete(issue.requestId);
      requested.delete(key);
    }
  });
  return {
    get: () => state,
    subscribe(listener) {
      listeners.add(listener);
      return () => listeners.delete(listener);
    },
    requestView(shopId, npcEntityId) {
      const id = net.sendIntent({ case: "shopViewRequest", value: create(ShopViewRequestSchema, { shopId, npcEntityId }) });
      viewRequests.add(id);
      set({ failed: false });
    },
    previewSell(items, npcEntityId) {
      const key = sellKey(items);
      if (requested.has(key)) return key;
      requested.add(key);
      const amounts = items.map((i) => create(ItemAmountSchema, { itemId: i.itemId, amount: i.amount }));
      const id = net.sendIntent({ case: "shopSellPreviewRequest", value: create(ShopSellPreviewRequestSchema, { items: amounts, npcEntityId }) });
      previewRequests.set(id, key);
      return key;
    },
    clearPreviews() {
      requested.clear();
      set({ previews: new Map() });
    },
    dispose() {
      offDown();
      offIssue();
      listeners.clear();
    },
  };
}
