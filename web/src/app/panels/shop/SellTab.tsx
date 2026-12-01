// 出售页（UI-SHOP-002）：背包里可卖给 NPC 的物品，批量勾选后经确认框报告出售意图。
// 默认只勾选未锁定的凡品与灵品，宝品及以上不能选入（高价值保护，02_requirements/15 §8）；锁定与 NPC 不收的物品禁用并说明。
import { useState, type ReactElement } from "react";
import { tsp } from "../../../i18n/shop";
import { Button, ConfirmDialog, type ButtonProps } from "../../../ui";
import { dialogState, money, ShopSlot, useConfirmTarget } from "./shop-parts";
import { defaultSellSelection, sellBlockOf, SHOP_SCREEN, wouldOverflow, type SellItem, type ShopSellView, type ShopSubmit } from "./shop-model";

export interface SellTabProps {
  readonly view: ShopSellView;
  readonly submit: ShopSubmit;
  readonly inline: boolean;
  readonly onSell: (instanceIds: readonly string[], requestId: string) => void;
}

export function SellTab({ view, submit, inline, onSell }: SellTabProps): ReactElement {
  const [picked, setPicked] = useState<readonly string[]>(() => defaultSellSelection(view.items));
  const [target, setTarget] = useConfirmTarget<readonly string[]>(submit);
  // 视图刷新后只保留仍在列表里且仍可出售的实例。
  const allowed = new Set(defaultSellSelection(view.items));
  const selected = picked.filter((id) => allowed.has(id));
  const toggle = (id: string): void => {
    if (!allowed.has(id)) return;
    setPicked(selected.includes(id) ? selected.filter((x) => x !== id) : [...selected, id]);
  };
  const firstEmpty = view.items.length === 0;
  return (
    <div className="shop-page" data-screen={SHOP_SCREEN.sell} data-shop-tab="sell" data-shop-state={firstEmpty ? "empty" : "ready"}>
      {view.buyback.nearFull ? (
        <p className="shop__banner" data-kind="warn" role="status" data-testid="shop-sell-near-full">
          {tsp("loc.ui.shop.sell.near_full", { used: view.buyback.used, capacity: view.buyback.capacity })}
        </p>
      ) : null}
      {firstEmpty ? (
        <p className="shop__note" data-testid="shop-first-empty">
          {tsp("loc.ui.shop.first_empty.sell")}
        </p>
      ) : (
        <>
          <SellToolbar count={selected.length} confirming={target !== null} onReset={() => setPicked(defaultSellSelection(view.items))} onClear={() => setPicked([])} onSell={() => setTarget(selected)} />
          <ul className="shop__list" aria-label={tsp("loc.ui.shop.sell.list")}>
            {view.items.map((item) => (
              <SellRow key={item.instanceId} item={item} checked={selected.includes(item.instanceId)} onToggle={() => toggle(item.instanceId)} />
            ))}
          </ul>
        </>
      )}
      {target === null ? null : <SellConfirm ids={target} view={view} submit={submit} inline={inline} onConfirm={(id) => onSell(target, id)} onCancel={() => setTarget(null)} />}
    </div>
  );
}

interface ToolbarProps {
  readonly count: number;
  readonly confirming: boolean;
  readonly onReset: () => void;
  readonly onClear: () => void;
  readonly onSell: () => void;
}

function SellToolbar({ count, confirming, onReset, onClear, onSell }: ToolbarProps): ReactElement {
  const label = tsp("loc.ui.shop.sell.button");
  const sell: ButtonProps = count === 0 ? { label, state: "disabled", disabledReason: tsp("loc.ui.shop.sell.none_selected"), onPress: () => undefined } : { label, state: "idle", onPress: onSell };
  return (
    <div className="shop__toolbar">
      <span className="shop__count" data-testid="shop-sell-count">
        {tsp("loc.ui.shop.sell.selected", { count })}
      </span>
      <span className="shop-row__dim">{tsp("loc.ui.shop.sell.default_note")}</span>
      <span className="shop__toolbar-actions">
        <Button label={tsp("loc.ui.shop.sell.reset")} state="idle" variant="secondary" onPress={onReset} key={`reset-${count}`} />
        <Button label={tsp("loc.ui.shop.sell.clear")} state="idle" variant="secondary" onPress={onClear} key={`clear-${count}`} />
        {/* 确认框开合与选择变化时换按钮实例：按钮的防连点锁只在状态变化时解开。 */}
        <Button key={`sell-${confirming ? "c" : "i"}-${count}`} {...sell} />
      </span>
    </div>
  );
}

function SellRow({ item, checked, onToggle }: { readonly item: SellItem; readonly checked: boolean; readonly onToggle: () => void }): ReactElement {
  const block = sellBlockOf(item);
  return (
    <li className="shop-row" data-sell-id={item.instanceId} data-blocked={block === null ? undefined : true}>
      <input className="shop-row__check" type="checkbox" aria-label={item.name} checked={checked} disabled={block !== null} onChange={onToggle} />
      <ShopSlot item={item} />
      <span className="shop-row__text">
        <span className="shop-row__name" data-quality={item.quality}>
          {item.name}
        </span>
        <span className="shop-row__price">{tsp("loc.ui.shop.sell.price", { price: money(item.currency, item.price) })}</span>
        {block === null ? null : <span className="shop-row__block">{tsp(`loc.ui.shop.sell.block.${block}`)}</span>}
      </span>
    </li>
  );
}

interface SellConfirmProps {
  readonly ids: readonly string[];
  readonly view: ShopSellView;
  readonly submit: ShopSubmit;
  readonly inline: boolean;
  readonly onConfirm: (requestId: string) => void;
  readonly onCancel: () => void;
}

function SellConfirm({ ids, view, submit, inline, onConfirm, onCancel }: SellConfirmProps): ReactElement {
  const overflow = wouldOverflow(view.buyback, ids.length);
  const facts = {
    object: tsp("loc.ui.shop.sell.confirm.object"),
    quantity: tsp("loc.ui.shop.sell.selected", { count: ids.length }),
    cost: tsp("loc.ui.shop.sell.confirm.cost"),
    result: tsp("loc.ui.shop.sell.confirm.result"),
  };
  const acks = overflow ? [tsp("loc.ui.shop.sell.overflow_ack", { capacity: view.buyback.capacity })] : [];
  return (
    <ConfirmDialog title={tsp("loc.ui.shop.sell.confirm.title")} facts={facts} acknowledgements={acks} confirmLabel={tsp("loc.ui.shop.sell.confirm.ok")} inline={inline} onConfirm={onConfirm} onCancel={onCancel} {...dialogState(submit)}>
      {tsp("loc.ui.shop.sell.confirm.body")}
    </ConfirmDialog>
  );
}
