// 购买页（UI-SHOP-001）：左为商品列表，右为所选商品与数量；购买走确认框，只报告意图。
// 数量上限、价格、限购与重置时间都读服务端视图；价格版本变了旧确认框作废，不自动重试（02_requirements/24 §9，NS-12）。
import { useEffect, useState, type ReactElement } from "react";
import { tsp } from "../../../i18n/shop";
import { Button, ConfirmDialog, QuantitySelector, type ButtonProps } from "../../../ui";
import { dialogState, money, remainingText, ShopSlot, useConfirmTarget } from "./shop-parts";
import { SHOP_SCREEN, undoVisible, type PurchaseUndo, type ShopBuyView, type ShopOffer, type ShopSubmit } from "./shop-model";

export interface BuyTabProps {
  readonly view: ShopBuyView;
  readonly nowMs: number;
  readonly submit: ShopSubmit;
  readonly inline: boolean;
  readonly onBuy: (offerId: string, quantity: number, requestId: string) => void;
  readonly onUndo: (orderId: string, requestId: string) => void;
  /** 关闭或放弃确认框：调用方清掉上一次命令的结果。 */
  readonly onDismiss?: () => void;
}

interface Pending {
  readonly offerId: string;
  readonly version: number;
  readonly quantity: number;
}

export function BuyTab(props: BuyTabProps): ReactElement {
  const { view } = props;
  const [selectedId, setSelectedId] = useState<string | null>(null);
  const [quantity, setQuantity] = useState(1);
  const [target, setTarget] = useConfirmTarget<Pending>(props.submit);
  // 服务端拒了旧价：不管商品版本变没变，旧价的确认框都作废。
  useEffect(() => {
    if (view.priceChanged) setTarget(null);
  }, [view.priceChanged, setTarget]);
  const cancel = (): void => {
    setTarget(null);
    props.onDismiss?.();
  };
  const select = (id: string): void => {
    if (id === (selected?.offerId ?? null)) return;
    setSelectedId(id);
    setQuantity(1);
  };
  // 没选过（或选中的商品下架了）时默认第一件，详情栏不空着（总指挥 2026-12-26）。
  const selected = view.offers.find((o) => o.offerId === selectedId) ?? view.offers[0] ?? null;
  // 价格版本变了（服务端刷新了新价），旧价的确认框作废。
  const confirming = target === null ? null : (view.offers.find((o) => o.offerId === target.offerId && o.version === target.version) ?? null);
  const firstEmpty = view.offers.length === 0;
  return (
    <div className="shop-page" data-screen={SHOP_SCREEN.buy} data-shop-tab="buy" data-shop-state={firstEmpty ? "empty" : "ready"}>
      {view.priceChanged ? (
        <p className="shop__banner" data-kind="warn" role="status" data-testid="shop-price-changed">
          {tsp("loc.ui.shop.price_changed")}
        </p>
      ) : null}
      {undoVisible(view.undo, props.nowMs) ? <UndoBar undo={view.undo} nowMs={props.nowMs} onUndo={props.onUndo} /> : null}
      {firstEmpty ? (
        <p className="shop__note" data-testid="shop-first-empty">
          {tsp("loc.ui.shop.first_empty.buy")}
        </p>
      ) : (
        <div className="shop__columns">
          <OfferList
            view={view}
            selectedId={selected?.offerId ?? null}
            onSelect={select}
            onQuickBuy={(o) => {
              // 右键商店物品直接购买一件（窗口规格 7）；现在买不了的只选中，让右侧详情说明原因。
              select(o.offerId);
              if (o.maxQuantity >= 1 && o.unavailableText === undefined) setTarget({ offerId: o.offerId, version: o.version, quantity: 1 });
            }}
          />
          <OfferDetail offer={selected} holding={selected === null ? 0n : view.wallet[selected.currency]} nowMs={props.nowMs} quantity={quantity} confirming={target !== null} onQuantity={setQuantity} onBuy={(o, q) => setTarget({ offerId: o.offerId, version: o.version, quantity: q })} />
        </div>
      )}
      {confirming === null || target === null ? null : (
        <BuyConfirm offer={confirming} quantity={target.quantity} submit={props.submit} inline={props.inline} onConfirm={(id) => props.onBuy(confirming.offerId, target.quantity, id)} onCancel={cancel} />
      )}
    </div>
  );
}

function UndoBar({ undo, nowMs, onUndo }: { readonly undo: PurchaseUndo; readonly nowMs: number; readonly onUndo: BuyTabProps["onUndo"] }): ReactElement {
  const time = remainingText(undo.expiresAtMs, nowMs) ?? "";
  return (
    <div className="shop__banner shop__undo" data-testid="shop-undo">
      <span>{tsp("loc.ui.shop.undo.text", { name: undo.name, quantity: undo.quantity, refund: money(undo.currency, undo.refund), time })}</span>
      <Button label={tsp("loc.ui.shop.undo.button")} state="idle" variant="secondary" onPress={(id) => onUndo(undo.orderId, id)} />
      {undo.errorText === undefined ? null : (
        <span className="shop-row__block" role="alert" data-testid="shop-undo-error">
          {tsp("loc.ui.shop.undo.failed", { reason: undo.errorText })}
        </span>
      )}
    </div>
  );
}

interface OfferListProps {
  readonly view: ShopBuyView;
  readonly selectedId: string | null;
  readonly onSelect: (offerId: string) => void;
  readonly onQuickBuy: (offer: ShopOffer) => void;
}

function OfferList({ view, selectedId, onSelect, onQuickBuy }: OfferListProps): ReactElement {
  return (
    <ul className="shop__list" aria-label={tsp("loc.ui.shop.list.buy")}>
      {view.offers.map((o) => (
        <li key={o.offerId} className="shop-row" data-offer-id={o.offerId} data-selected={o.offerId === selectedId ? true : undefined} onClick={() => onSelect(o.offerId)}
          onContextMenu={(e) => {
            e.preventDefault();
            onQuickBuy(o);
          }}
        >
          <ShopSlot item={o} onPress={() => onSelect(o.offerId)} />
          <OfferText offer={o} holding={view.wallet[o.currency]} />
        </li>
      ))}
    </ul>
  );
}

/** 数量上限或不能买的原因：服务端给了不可购买原因就显示它，否则是卡住数量的那一项。 */
const blockedText = (offer: ShopOffer): string => offer.unavailableText ?? tsp(`loc.ui.shop.max.${offer.maxReason}`);

function limitText(offer: ShopOffer, nowMs: number): string {
  const { limit } = offer;
  if (limit === null) return tsp("loc.ui.shop.no_limit");
  const text = tsp("loc.ui.shop.limit", { period: tsp(`loc.ui.shop.period.${limit.period}`), remaining: limit.remaining, total: limit.total });
  const time = remainingText(limit.resetAtMs, nowMs);
  return time === null ? text : `${text} · ${tsp("loc.ui.shop.reset", { time })}`;
}

/** 商品行只有两行：名称；单价（钱不够买一件时标红）与限购余量简写。其余在右侧详情。 */
function OfferText({ offer, holding }: { readonly offer: ShopOffer; readonly holding: bigint }): ReactElement {
  return (
    <span className="shop-row__text">
      <span className="shop-row__name" data-quality={offer.quality}>
        {offer.name}
      </span>
      <span className="shop-row__line">
        <span className="shop-row__price" data-short={holding < offer.price ? true : undefined}>
          {money(offer.currency, offer.price)}
        </span>
        {offer.limit === null ? null : <span className="shop-row__dim">{tsp("loc.ui.shop.limit_short", { remaining: offer.limit.remaining, total: offer.limit.total })}</span>}
      </span>
    </span>
  );
}

interface DetailProps {
  readonly offer: ShopOffer | null;
  readonly nowMs: number;
  /** 所选商品货币的持有量：钱不够买一件时单价标红，与左侧列表一致。 */
  readonly holding: bigint;
  readonly quantity: number;
  readonly confirming: boolean;
  readonly onQuantity: (n: number) => void;
  readonly onBuy: (offer: ShopOffer, quantity: number) => void;
}

function OfferDetail({ offer, holding, nowMs, quantity, confirming, onQuantity, onBuy }: DetailProps): ReactElement {
  if (offer === null) {
    return (
      <section className="shop__detail" data-testid="shop-detail">
        <p className="shop__note">{tsp("loc.ui.shop.pick_hint")}</p>
      </section>
    );
  }
  const reason = blockedText(offer);
  const blocked = offer.maxQuantity <= 0;
  const qty = Math.min(Math.max(1, quantity), Math.max(1, offer.maxQuantity));
  const qtyView = blocked ? ({ view: "disabled", disabledReason: "" } as const) : ({ view: "ready" } as const);
  const buy: ButtonProps = blocked ? { label: tsp("loc.ui.shop.buy"), state: "disabled", disabledReason: reason, onPress: () => undefined } : { label: tsp("loc.ui.shop.buy"), state: "idle", onPress: () => onBuy(offer, qty) };
  return (
    <section className="shop__detail" data-testid="shop-detail">
      <div className="shop__detail-head">
        <ShopSlot item={offer} />
        <span className="shop-row__name" data-quality={offer.quality}>
          {offer.name}
        </span>
      </div>
      <p className="shop__fact">
        {tsp("loc.ui.shop.unit_price")}{" "}
        <span className="shop-row__price" data-short={holding < offer.price ? true : undefined}>
          {money(offer.currency, offer.price)}
        </span>
      </p>
      <p className="shop__fact shop-row__dim">
        {offer.bound ? tsp("loc.ui.shop.bound") : tsp("loc.ui.shop.unbound")} · {tsp(`loc.ui.shop.dest.${offer.destination}`)}
      </p>
      <p className="shop__fact shop-row__dim">{limitText(offer, nowMs)}</p>
      <QuantitySelector label={tsp("loc.ui.shop.quantity")} value={qty} min={1} max={Math.max(1, offer.maxQuantity)} maxReason={reason} onChange={onQuantity} {...qtyView} />
      {/* 确认框开合时换一个按钮实例：按钮的防连点锁只在状态变化时解开，取消后要能再按。 */}
      <Button key={confirming ? "confirming" : "idle"} {...buy} />
    </section>
  );
}

interface BuyConfirmProps {
  readonly offer: ShopOffer;
  readonly quantity: number;
  readonly submit: ShopSubmit;
  readonly inline: boolean;
  readonly onConfirm: (requestId: string) => void;
  readonly onCancel: () => void;
}

function BuyConfirm({ offer, quantity, submit, inline, onConfirm, onCancel }: BuyConfirmProps): ReactElement {
  const facts = {
    object: offer.name,
    quantity: tsp("loc.ui.shop.confirm.quantity", { n: quantity }),
    // 总价是服务端单价乘数量（显示用的乘法，不是定价）；结算仍以服务端为准。
    cost: quantity === 1 ? tsp("loc.ui.shop.confirm.cost_one", { total: money(offer.currency, offer.price) }) : tsp("loc.ui.shop.confirm.cost_many", { price: money(offer.currency, offer.price), n: quantity, total: offer.price * BigInt(quantity) }),
    result: tsp(`loc.ui.shop.confirm.result.${offer.destination}`),
  };
  return (
    <ConfirmDialog title={tsp("loc.ui.shop.confirm.title")} facts={facts} confirmLabel={tsp("loc.ui.shop.confirm.ok")} inline={inline} onConfirm={onConfirm} onCancel={onCancel} {...dialogState(submit)}>
      {offer.bound ? <p className="shop__dialog-line">{tsp("loc.ui.shop.confirm.bound_note")}</p> : null}
      <p className="shop__dialog-line" data-merge={offer.mergesIntoStack ? "warn" : "note"}>
        {offer.mergesIntoStack ? tsp("loc.ui.shop.confirm.merge_warn") : tsp("loc.ui.shop.confirm.merge_note")}
      </p>
    </ConfirmDialog>
  );
}
