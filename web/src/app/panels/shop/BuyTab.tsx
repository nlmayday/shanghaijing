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
    if (id === selectedId) return;
    setSelectedId(id);
    setQuantity(1);
  };
  const selected = view.offers.find((o) => o.offerId === selectedId) ?? null;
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
          <OfferList view={view} nowMs={props.nowMs} selectedId={selectedId} onSelect={select} />
          <OfferDetail offer={selected} view={view} quantity={quantity} confirming={target !== null} onQuantity={setQuantity} onBuy={(o, q) => setTarget({ offerId: o.offerId, version: o.version, quantity: q })} />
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
  readonly nowMs: number;
  readonly selectedId: string | null;
  readonly onSelect: (offerId: string) => void;
}

function OfferList({ view, nowMs, selectedId, onSelect }: OfferListProps): ReactElement {
  return (
    <ul className="shop__list" aria-label={tsp("loc.ui.shop.list.buy")}>
      {view.offers.map((o) => (
        <li key={o.offerId} className="shop-row" data-offer-id={o.offerId} data-selected={o.offerId === selectedId ? true : undefined} onClick={() => onSelect(o.offerId)}>
          <ShopSlot item={o} onPress={() => onSelect(o.offerId)} />
          <OfferText offer={o} holding={view.wallet[o.currency]} nowMs={nowMs} />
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

function OfferText({ offer, holding, nowMs }: { readonly offer: ShopOffer; readonly holding: bigint; readonly nowMs: number }): ReactElement {
  const currency = tsp(`loc.ui.shop.currency.${offer.currency}`);
  return (
    <span className="shop-row__text">
      <span className="shop-row__name" data-quality={offer.quality}>
        {offer.name}
      </span>
      <span className="shop-row__line">
        <span className="shop-row__price">{money(offer.currency, offer.price)}</span>
        <span className="shop-row__dim">{tsp("loc.ui.shop.holding", { currency, amount: holding })}</span>
      </span>
      <span className="shop-row__line shop-row__dim">
        {offer.bound ? tsp("loc.ui.shop.bound") : tsp("loc.ui.shop.unbound")} · {tsp(`loc.ui.shop.dest.${offer.destination}`)}
      </span>
      <span className="shop-row__line shop-row__dim">{limitText(offer, nowMs)}</span>
      {offer.maxQuantity <= 0 ? <span className="shop-row__block">{blockedText(offer)}</span> : null}
    </span>
  );
}

interface DetailProps {
  readonly offer: ShopOffer | null;
  readonly view: ShopBuyView;
  readonly quantity: number;
  readonly confirming: boolean;
  readonly onQuantity: (n: number) => void;
  readonly onBuy: (offer: ShopOffer, quantity: number) => void;
}

function OfferDetail({ offer, view, quantity, confirming, onQuantity, onBuy }: DetailProps): ReactElement {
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
  const qtyView = blocked ? ({ view: "disabled", disabledReason: reason } as const) : ({ view: "ready" } as const);
  const buy: ButtonProps = blocked ? { label: tsp("loc.ui.shop.buy"), state: "disabled", disabledReason: reason, onPress: () => undefined } : { label: tsp("loc.ui.shop.buy"), state: "idle", onPress: () => onBuy(offer, qty) };
  const currency = tsp(`loc.ui.shop.currency.${offer.currency}`);
  return (
    <section className="shop__detail" data-testid="shop-detail">
      <div className="shop__detail-head">
        <ShopSlot item={offer} />
        <span className="shop-row__name" data-quality={offer.quality}>
          {offer.name}
        </span>
      </div>
      <p className="shop__fact">{tsp("loc.ui.shop.unit_price", { price: money(offer.currency, offer.price) })}</p>
      <p className="shop__fact shop-row__dim">{tsp("loc.ui.shop.holding", { currency, amount: view.wallet[offer.currency] })}</p>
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
    cost: tsp("loc.ui.shop.confirm.cost", { price: money(offer.currency, offer.price), n: quantity }),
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
