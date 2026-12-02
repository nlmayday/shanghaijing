// 回购页（UI-SHOP-002）：最近卖给 NPC 的物品，显示回购价、剩余时间与项数上限；余额不足、背包满、已到期时按钮禁用并说明。
// 回购价与期限都读服务端视图（02_requirements/24 §8.2）；回购经确认框只报告意图。
import { type ReactElement } from "react";
import { tsp } from "../../../i18n/shop";
import { Button, ConfirmDialog, type ButtonProps } from "../../../ui";
import { dialogState, money, remainingText, ShopSlot, useConfirmTarget } from "./shop-parts";
import { SHOP_SCREEN, type BuybackEntry, type ShopBuybackView, type ShopSubmit } from "./shop-model";

export interface BuybackTabProps {
  readonly view: ShopBuybackView;
  readonly nowMs: number;
  readonly submit: ShopSubmit;
  readonly inline: boolean;
  readonly onBuyback: (entryId: string, requestId: string) => void;
  readonly onDismiss?: () => void;
}

export function BuybackTab({ view, nowMs, submit, inline, onBuyback, onDismiss }: BuybackTabProps): ReactElement {
  const [target, setTarget] = useConfirmTarget<BuybackEntry>(submit);
  const firstEmpty = view.entries.length === 0;
  return (
    <div className="shop-page" data-screen={SHOP_SCREEN.buyback} data-shop-tab="buyback" data-shop-state={firstEmpty ? "empty" : "ready"}>
      <p className="shop__count" data-testid="shop-buyback-usage">
        {tsp("loc.ui.shop.buyback.usage", { used: view.usage.used, capacity: view.usage.capacity })}
      </p>
      {view.usage.nearFull ? (
        <p className="shop__banner" data-kind="warn" role="status" data-testid="shop-buyback-near-full">
          {tsp("loc.ui.shop.buyback.near_full", { used: view.usage.used, capacity: view.usage.capacity })}
        </p>
      ) : null}
      {firstEmpty ? (
        <p className="shop__note" data-testid="shop-first-empty">
          {tsp("loc.ui.shop.first_empty.buyback")}
        </p>
      ) : (
        <ul className="shop__list" aria-label={tsp("loc.ui.shop.buyback.list")}>
          {view.entries.map((e) => (
            <EntryRow key={e.entryId} entry={e} nowMs={nowMs} confirming={target !== null} onPick={() => setTarget(e)} />
          ))}
        </ul>
      )}
      {target === null ? null : <BuybackConfirm entry={target} submit={submit} inline={inline} onConfirm={(id) => onBuyback(target.entryId, id)} onCancel={() => {
        setTarget(null);
        onDismiss?.();
      }} />}
    </div>
  );
}

/** 不能回购的原因：到期优先，其次服务端给的余额不足或背包满。 */
function blockText(entry: BuybackEntry, time: string | null): string | null {
  if (time === null) return tsp("loc.ui.shop.buyback.expired");
  return entry.block === null ? null : tsp(`loc.ui.shop.buyback.block.${entry.block}`);
}

interface EntryRowProps {
  readonly entry: BuybackEntry;
  readonly nowMs: number;
  readonly confirming: boolean;
  readonly onPick: () => void;
}

function EntryRow({ entry, nowMs, confirming, onPick }: EntryRowProps): ReactElement {
  const time = remainingText(entry.expiresAtMs, nowMs);
  const reason = blockText(entry, time);
  const label = tsp("loc.ui.shop.buyback.button");
  const button: ButtonProps = reason === null ? { label, state: "idle", variant: "secondary", onPress: onPick } : { label, state: "disabled", disabledReason: reason, hideNote: true, variant: "secondary", onPress: () => undefined };
  return (
    <li className="shop-row" data-entry-id={entry.entryId} data-blocked={reason === null ? undefined : true}>
      <ShopSlot item={entry} />
      <span className="shop-row__text">
        <span className="shop-row__name" data-quality={entry.quality}>
          {entry.name}
        </span>
        <span className="shop-row__line">
          <span className="shop-row__price">{tsp("loc.ui.shop.buyback.price", { price: money(entry.currency, entry.price) })}</span>
          {time === null ? null : <span className="shop-row__dim">{tsp("loc.ui.shop.buyback.remaining", { time })}</span>}
        </span>
        {reason === null ? null : <span className="shop-row__block">{reason}</span>}
      </span>
      {/* 确认框开合时换按钮实例：按钮的防连点锁只在状态变化时解开，取消后要能再按。 */}
      <Button key={confirming ? "confirming" : "idle"} {...button} />
    </li>
  );
}

interface BuybackConfirmProps {
  readonly entry: BuybackEntry;
  readonly submit: ShopSubmit;
  readonly inline: boolean;
  readonly onConfirm: (requestId: string) => void;
  readonly onCancel: () => void;
}

function BuybackConfirm({ entry, submit, inline, onConfirm, onCancel }: BuybackConfirmProps): ReactElement {
  const facts = {
    object: entry.name,
    quantity: tsp("loc.ui.shop.confirm.quantity", { n: entry.count }),
    cost: money(entry.currency, entry.price),
    result: tsp("loc.ui.shop.buyback.confirm.result"),
  };
  return (
    <ConfirmDialog title={tsp("loc.ui.shop.buyback.confirm.title")} facts={facts} confirmLabel={tsp("loc.ui.shop.buyback.confirm.ok")} inline={inline} onConfirm={onConfirm} onCancel={onCancel} {...dialogState(submit)}>
      {tsp("loc.ui.shop.buyback.confirm.body")}
    </ConfirmDialog>
  );
}
