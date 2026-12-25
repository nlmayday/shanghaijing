// 接到资产会话的商店窗口（P2-C07）：商店视图与出售预览取自服务端（ShopStore），钱包与背包取自资产视图；
// 购买、撤销、出售、回购走资产命令（request_id、等待、五种结果由资产会话管）。不先在本地显示成功：
// 命令成功后重新取商店视图，价格已变化时提示新价、关掉旧价确认框、重新取视图，不自动重试。
// 进战斗或离开 NPC 距离的关闭由世界层经 closedReason 给（P2-S04 之后接线）。
import { useCallback, useEffect, useMemo, useRef, useState, useSyncExternalStore, type ReactElement } from "react";
import { ErrorCode } from "../../../gen/shj/v1/errors_pb";
import { lookupCopy } from "../../../i18n";
import { errorCopyKey } from "../../../i18n/errors";
import { tsp } from "../../../i18n/shop";
import { useAssetSnapshot, type AssetSession } from "../../../state/asset";
import { commandControl, buttonStateOf } from "../../../state/asset/control";
import type { AssetCommandSpec } from "../../../state/asset/command";
import { buybackSpec, buySpec, sellSpec, undoSpec } from "../../../state/asset/shop-commands";
import { sellKey, type ShopStore } from "../../../state/asset/shop";
import { targetBusy, type AssetSnapshot } from "../../../state/asset/table";
import { ContainerKind } from "../../../gen/shj/v1/asset_types_pb";
import { containerViewFromAssets, type BagCatalog } from "../bag/bag-assets";
import { accessBlockOf, buybackOnlyShopView, sellCandidates, shopBuybackViewFrom, shopBuyViewFrom, shopSellViewFrom } from "./shop-assets";
import type { SellSelection, ShopSubmit, ShopTab } from "./shop-model";
import { ShopWindow, type ShopWindowProps } from "./ShopWindow";

export type ConnectedShopWindowProps = Omit<ShopWindowProps, "phase" | "buy" | "sell" | "buyback" | "bag" | "submit" | "onBuy" | "onUndo" | "onSell" | "onBuyback" | "onSelectionChange" | "onDismiss"> & {
  readonly session: AssetSession;
  readonly store: ShopStore;
  readonly catalog: BagCatalog;
  readonly shopId: string;
  /** 商店 NPC 的实体 ID（命令带上，服务端做距离检查）。 */
  readonly npcEntityId: bigint;
  /** NPC 只有出售回购、没有商店（后端 2026-12-25）：不要商店视图，回购列表取资产视图，只开出售与回购两页。 */
  readonly buybackOnly?: boolean;
  /** NPC 有商店、没有出售回购服务：只开购买页（收购只在有出售回购服务的 NPC 处）。 */
  readonly buyOnly?: boolean;
};

const BUYBACK_ONLY_TABS: readonly ShopTab[] = ["sell", "buyback"];
const BUY_ONLY_TABS: readonly ShopTab[] = ["buy"];

type Kind = "buy" | "undo" | "sell" | "buyback";
interface Active {
  readonly kind: Kind;
  readonly spec: AssetCommandSpec;
}

const PRICE_CHANGED: readonly ErrorCode[] = [ErrorCode.SHOP_PRICE_CHANGED, ErrorCode.SHOP_OFFER_CHANGED];

const errorText = (code: ErrorCode): string => lookupCopy(errorCopyKey(code));

/** 当前这笔命令在窗口里的状态（只有 undo 以外的命令走确认框）。 */
function submitOf(snapshot: AssetSnapshot, active: Active | null): ShopSubmit {
  if (active === null) return { state: "idle" };
  const control = commandControl(snapshot, active.spec);
  if (control.kind === "error") return { state: "error", errorText: errorText(control.code) };
  if (control.kind === "disabled") {
    const b = buttonStateOf(control);
    return { state: "error", errorText: b.state === "disabled" ? b.disabledReason : "" };
  }
  return { state: control.kind };
}

function useShopState(store: ShopStore): ReturnType<ShopStore["get"]> {
  return useSyncExternalStore(store.subscribe, store.get);
}

export function ConnectedShopWindow({ session, store, catalog, shopId, npcEntityId, initialTab, buybackOnly = false, buyOnly = false, ...rest }: ConnectedShopWindowProps): ReactElement {
  const snapshot = useAssetSnapshot(session);
  const shop = useShopState(store);
  const [tab, setTab] = useState<ShopTab>(initialTab);
  const [active, setActive] = useState<Active | null>(null);
  const [priceChanged, setPriceChanged] = useState(false);
  const [selected, setSelected] = useState<readonly string[]>([]);
  const handled = useRef(new Set<string>());
  const { assets } = snapshot;

  // 商店只从 NPC 交互打开、必须带商店 ID；没有 ID 时不向服务端要视图，窗口显示错误态（总指挥 2026-12-08）。
  const noShop = shopId === "" && !buybackOnly;
  const refresh = useCallback((): void => {
    if (shopId === "") return;
    store.requestView(shopId, npcEntityId);
    store.clearPreviews();
  }, [store, shopId, npcEntityId]);

  useEffect(() => {
    if (shopId !== "") store.requestView(shopId, npcEntityId);
  }, [store, shopId, npcEntityId]);

  // 出售页：向服务端要整个背包的出售预览（单价、阻止原因）；背包变了键就变，自然重新要。
  const candidates = useMemo(() => sellCandidates(assets), [assets]);
  const candidateKey = sellKey(candidates);
  useEffect(() => {
    if (tab === "sell" && candidates.length > 0) store.previewSell(candidates, npcEntityId);
    // eslint-disable-next-line react-hooks/exhaustive-deps -- 只在页签或背包内容（键）变化时请求
  }, [tab, candidateKey, store, npcEntityId]);

  // 命令有了最终结果：成功就重新取商店视图；价格或商品已变化就提示、关掉旧确认框、重新取视图，不重试。
  const entry = active === null ? undefined : snapshot.commands.get(active.spec.key);
  useEffect(() => {
    if (entry === undefined || handled.current.has(entry.requestId)) return;
    if (entry.phase === "success") {
      handled.current.add(entry.requestId);
      refresh();
    } else if (entry.phase === "rejected" && active?.kind === "buy" && PRICE_CHANGED.includes(entry.errorCode)) {
      handled.current.add(entry.requestId);
      setPriceChanged(true);
      refresh();
      session.dismiss(entry.key);
    }
  }, [entry, active, refresh, session]);

  const selection: SellSelection | null = useMemo(() => {
    const refs = candidates.filter((c) => selected.includes(c.itemId));
    const pv = refs.length === 0 ? undefined : shop.previews.get(sellKey(refs));
    return pv === undefined ? null : { ids: selected, total: pv.total, evictCount: pv.evictCount, sellable: pv.sellable };
  }, [candidates, selected, shop.previews]);

  const run = useCallback(
    (kind: Kind, spec: AssetCommandSpec): void => {
      setActive({ kind, spec });
      void session.submit(spec);
    },
    [session],
  );

  const synthetic = useMemo(() => (buybackOnly ? buybackOnlyShopView(assets, npcEntityId) : null), [buybackOnly, assets, npcEntityId]);
  const view = synthetic ?? shop.view;
  const buy = view === null || buybackOnly ? null : shopBuyViewFrom(view, assets, catalog, priceChanged);
  const undoFailed = active?.kind === "undo" && entry !== undefined && (entry.phase === "rejected" || entry.phase === "failed" || entry.phase === "retryable");
  const buyView = buy === null || buy.undo === null || !undoFailed || entry === undefined ? buy : { ...buy, undo: { ...buy.undo, errorText: errorText(entry.errorCode) } };
  const blocked = view === null ? null : accessBlockOf(view.access);

  const onBuy = (offerId: string, quantity: number): void => {
    const o = view?.offers.find((x) => x.offerId === offerId);
    if (o === undefined) return;
    setPriceChanged(false);
    run("buy", buySpec({ shopId, offerId, offerVersion: o.offerVersion, unitPrice: o.unitPrice, quantity, currencyId: o.currencyId, npcEntityId }));
  };
  const onSell = (ids: readonly string[]): void => {
    const refs = candidates.filter((c) => ids.includes(c.itemId));
    if (selection === null || refs.length === 0) return;
    run("sell", sellSpec(refs, selection.total, npcEntityId));
  };
  const onBuyback = (entryId: string): void => {
    const e = view?.buyback?.entries.find((x) => x.buybackEntryId === entryId);
    if (e !== undefined) run("buyback", buybackSpec(entryId, e.price, npcEntityId, e.currencyId));
  };
  const onSelectionChange = (ids: readonly string[]): void => {
    setSelected(ids);
    const refs = candidates.filter((c) => ids.includes(c.itemId));
    if (refs.length > 0) store.previewSell(refs, npcEntityId);
  };
  const onDismiss = (): void => {
    if (active !== null) session.dismiss(active.spec.key);
    setActive(null);
  };

  // 预览失败（总指挥 2026-12-02）：整份背包的预览失败时出售页显示错误与重试；所选物品的预览失败时工具栏写原因、给重试。
  const selectedRefs = candidates.filter((c) => selected.includes(c.itemId));
  const listError = shop.previewErrors.get(candidateKey);
  const pickError = selectedRefs.length === 0 ? undefined : shop.previewErrors.get(sellKey(selectedRefs));
  const baseSell = view === null ? null : shopSellViewFrom(view, assets, catalog, shop.previews.get(candidateKey) ?? null, selection);
  const sellView = baseSell === null || pickError === undefined ? baseSell : { ...baseSell, previewError: errorText(pickError) };
  const onRetryPreview = (): void => {
    if (listError !== undefined) store.retryPreview(candidates, npcEntityId);
    if (pickError !== undefined) store.retryPreview(selectedRefs, npcEntityId);
  };
  const sellErrorProps = { ...(listError === undefined ? {} : { sellError: errorText(listError) }), onRetryPreview };
  const phase = noShop ? "error" : view === null ? (shop.failed ? "error" : "loading") : blocked !== null ? "disabled" : "ready";
  const common = { ...rest, initialTab, nowMs: rest.nowMs };
  return (
    <ShopWindow
      {...common}
      {...(buybackOnly ? { tabs: BUYBACK_ONLY_TABS } : buyOnly ? { tabs: BUY_ONLY_TABS } : {})}
      phase={phase}
      buy={buyView}
      sell={sellView}
      {...sellErrorProps}
      buyback={view === null ? null : shopBuybackViewFrom(view, catalog)}
      bag={containerViewFromAssets(assets, ContainerKind.BAG, catalog, (id) => targetBusy(snapshot, id))}
      submit={submitOf(snapshot, active)}
      errorText={tsp(noShop ? "loc.ui.shop.no_shop" : "loc.ui.shop.load_failed")}
      disabledReason={blocked === null ? "" : tsp(`loc.ui.shop.access.${blocked}`)}
      {...(noShop ? {} : { onRetry: () => store.requestView(shopId, npcEntityId) })}
      onTabChange={(t) => {
        setTab(t);
        rest.onTabChange?.(t);
      }}
      onBuy={onBuy}
      onUndo={(orderId) => run("undo", undoSpec(orderId, npcEntityId))}
      onSell={onSell}
      onBuyback={onBuyback}
      onSelectionChange={onSelectionChange}
      onDismiss={onDismiss}
    />
  );
}
