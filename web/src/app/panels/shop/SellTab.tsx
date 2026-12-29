// 出售页（UI-SHOP-002）：背包里可卖给 NPC 的物品，批量勾选后经确认框报告出售意图。
// 默认只勾选未锁定的凡品与灵品，宝品及以上不能选入（高价值保护，02_requirements/15 §8）；锁定与 NPC 不收的物品禁用并说明。
import { useEffect, useRef, useState, type ReactElement } from "react";
import { tsp } from "../../../i18n/shop";
import { Button, ConfirmDialog, type ButtonProps } from "../../../ui";
import { dialogState, money, ShopSlot, useConfirmTarget } from "./shop-parts";
import type { SellFocus } from "./ShopWindow";
import { defaultSellSelection, sameIds, sellBlockOf, SHOP_SCREEN, type SellBlock, type SellItem, type SellSelection, type ShopSellView, type ShopSubmit } from "./shop-model";

export interface SellTabProps {
  readonly view: ShopSellView;
  readonly submit: ShopSubmit;
  readonly inline: boolean;
  /** 从停靠背包右键出售的一件（窗口规格 7）：能卖就只选它并弹确认框，不能卖就就地说明原因。 */
  readonly focus?: SellFocus | null;
  readonly onSell: (instanceIds: readonly string[], requestId: string) => void;
  /** 所选实例变化：调用方据此向服务端要出售预览（合计与将挤掉的回购条数）。 */
  readonly onSelectionChange?: (instanceIds: readonly string[]) => void;
  readonly onDismiss?: () => void;
  /** 预览请求失败后按“重试”：调用方重新向服务端要预览。 */
  readonly onRetryPreview?: () => void;
}

export function SellTab({ view, submit, inline, focus = null, onSell, onSelectionChange, onDismiss, onRetryPreview }: SellTabProps): ReactElement {
  const [picked, setPicked] = useState<readonly string[]>(() => defaultSellSelection(view.items));
  const [target, setTarget] = useConfirmTarget<readonly string[]>(submit);
  // 视图刷新后只保留仍在列表里且仍可出售的实例。
  const allowed = new Set(defaultSellSelection(view.items));
  const selected = picked.filter((id) => allowed.has(id));
  const focusBlock = useSellFocus(focus, view, allowed, selected, setPicked, setTarget);
  const toggle = (id: string): void => {
    if (!allowed.has(id)) return;
    setPicked(selected.includes(id) ? selected.filter((x) => x !== id) : [...selected, id]);
  };
  const firstEmpty = view.items.length === 0;
  const selectedKey = selected.join("|");
  useEffect(() => {
    onSelectionChange?.(selected);
    // eslint-disable-next-line react-hooks/exhaustive-deps -- 只在所选实例变化时报告
  }, [selectedKey]);
  // 服务端对“当前所选”的预览；没回来或不是这一批时为 null，出售按钮等它。
  const preview = view.selection !== null && sameIds(view.selection.ids, selected) ? view.selection : null;
  const cancel = (): void => {
    setTarget(null);
    onDismiss?.();
  };
  return (
    <div className="shop-page" data-screen={SHOP_SCREEN.sell} data-shop-tab="sell" data-shop-state={firstEmpty ? "empty" : "ready"}>
      {view.buyback.nearFull ? (
        <p className="shop__banner" data-kind="warn" role="status" data-testid="shop-sell-near-full">
          {tsp("loc.ui.shop.sell.near_full", { used: view.buyback.used, capacity: view.buyback.capacity })}
        </p>
      ) : null}
      {focusBlock === null ? null : (
        <p className="shop__banner" data-kind="warn" role="status" data-testid="shop-sell-block">
          {tsp(`loc.ui.shop.sell.block.${focusBlock}`)}
        </p>
      )}
      {firstEmpty ? (
        <p className="shop__note" data-testid="shop-first-empty">
          {tsp("loc.ui.shop.first_empty.sell")}
        </p>
      ) : (
        <>
          <SellToolbar
            count={selected.length}
            sellable={view.items.some((i) => sellBlockOf(i) === null)}
            verifying={selected.length > 0 && preview === null && view.previewError === undefined}
            error={selected.length > 0 && preview === null ? (view.previewError ?? null) : null}
            confirming={target !== null}
            onReset={() => setPicked(defaultSellSelection(view.items))}
            onClear={() => setPicked([])}
            onSell={() => setTarget(selected)}
            onRetry={onRetryPreview}
          />
          <p className="shop__note" data-testid="shop-sell-scope">
            {tsp("loc.ui.shop.sell.scope_note")}
          </p>
          <ul className="shop__list" aria-label={tsp("loc.ui.shop.sell.list")}>
            {/* NPC 只收装备（24§7）：不收购的物品不逐行列出，末尾折成一行“n 件不可出售”（巡检 2026-12-29，总指挥裁定 5）。 */}
            {view.items.filter((i) => i.block !== "not_accepted").map((item) => (
              <SellRow key={item.instanceId} item={item} checked={selected.includes(item.instanceId)} onToggle={() => toggle(item.instanceId)} />
            ))}
            <UnsellableRow count={view.items.filter((i) => i.block === "not_accepted").length} />
          </ul>
        </>
      )}
      {target === null || preview === null ? null : <SellConfirm ids={target} preview={preview} submit={submit} inline={inline} onConfirm={(id) => onSell(target, id)} onCancel={cancel} />}
    </div>
  );
}

/** 处理停靠背包右键出售的那一件（每个 seq 只处理一次）；返回不能卖的原因，能卖时为 null。 */
function useSellFocus(focus: SellFocus | null, view: ShopSellView, allowed: ReadonlySet<string>, selected: readonly string[], setPicked: (ids: readonly string[]) => void, setTarget: (ids: readonly string[] | null) => void): SellBlock | null {
  const done = useRef(0);
  const [block, setBlock] = useState<SellBlock | null>(null);
  useEffect(() => {
    if (focus === null || focus.seq === done.current) return;
    done.current = focus.seq;
    if (allowed.has(focus.id)) {
      setBlock(null);
      if (focus.mode === "pick") {
        setPicked(focus.fresh === true ? [focus.id] : toggled(selected, focus.id));
        return;
      }
      setPicked([focus.id]);
      setTarget([focus.id]);
      return;
    }
    const item = view.items.find((i) => i.instanceId === focus.id);
    setBlock((item === undefined ? null : sellBlockOf(item)) ?? "not_accepted");
    // eslint-disable-next-line react-hooks/exhaustive-deps -- 只在新的右键出售到来时处理
  }, [focus?.seq]);
  return block;
}

const toggled = (ids: readonly string[], id: string): readonly string[] => (ids.includes(id) ? ids.filter((x) => x !== id) : [...ids, id]);

interface ToolbarProps {
  readonly count: number;
  /** 有没有能卖的物品：一件都没有时三个按钮整组禁用，只写一条“暂无可出售的装备”（总指挥 2026-12-25）。 */
  readonly sellable: boolean;
  /** 服务端还没回所选物品的预览。 */
  readonly verifying: boolean;
  /** 所选物品的预览请求失败的原因：出售按钮仍禁用，旁边给“重试”（总指挥 2026-12-02）。 */
  readonly error: string | null;
  readonly confirming: boolean;
  readonly onReset: () => void;
  readonly onClear: () => void;
  readonly onSell: () => void;
  readonly onRetry: (() => void) | undefined;
}

function sellButton(count: number, verifying: boolean, error: string | null, onSell: () => void): ButtonProps {
  const label = tsp("loc.ui.shop.sell.button");
  const off = (disabledReason: string): ButtonProps => ({ label, state: "disabled", disabledReason, onPress: () => undefined });
  if (count === 0) return off(tsp("loc.ui.shop.sell.none_selected"));
  if (error !== null) return off(error);
  return verifying ? off(tsp("loc.ui.shop.sell.verifying")) : { label, state: "idle", onPress: onSell };
}

function SellToolbar({ count, sellable, verifying, error, confirming, onReset, onClear, onSell, onRetry }: ToolbarProps): ReactElement {
  // 没有能卖的：只有“出售已选”禁用并写原因，重选与全不选保持正常（巡检 2026-12-29，总指挥裁定 5）。
  if (!sellable) {
    return (
      <div className="shop__toolbar">
        <span className="shop__count" data-testid="shop-sell-count">
          {tsp("loc.ui.shop.sell.selected", { count })}
        </span>
        <span className="shop__toolbar-actions">
          <Button label={tsp("loc.ui.shop.sell.reset")} state="idle" variant="secondary" onPress={onReset} />
          <Button label={tsp("loc.ui.shop.sell.clear")} state="idle" variant="secondary" onPress={onClear} />
          <Button label={tsp("loc.ui.shop.sell.button")} state="disabled" disabledReason={tsp("loc.ui.shop.sell.nothing_sellable")} onPress={() => undefined} />
        </span>
      </div>
    );
  }
  const sell = sellButton(count, verifying, error, onSell);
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
        {error !== null && onRetry !== undefined ? <Button label={tsp("loc.ui.shop.sell.retry_preview")} state="idle" variant="secondary" onPress={onRetry} key={`retry-${error}`} /> : null}
        <Button key={`sell-${confirming ? "c" : "i"}-${count}-${verifying ? "v" : "r"}-${error === null ? "" : "e"}`} {...sell} />
      </span>
    </div>
  );
}

/** 不收购物品折成的一行；没有就不显示。 */
function UnsellableRow({ count }: { readonly count: number }): ReactElement | null {
  if (count === 0) return null;
  return (
    <li className="shop-row shop-row--fold" data-testid="shop-sell-unsellable" data-tone="muted">
      {tsp("loc.ui.shop.sell.unsellable", { count })}
    </li>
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
        {/* 不收购的行不写“所得 灵石 0”，原因用次要灰色（不是报错的红字，总指挥 2026-12-25）；锁定等其余原因照旧醒目。 */}
        {block === "not_accepted" ? null : <span className="shop-row__price">{tsp("loc.ui.shop.sell.price", { price: money(item.currency, item.price) })}</span>}
        {block === null ? null : (
          <span className="shop-row__block" data-tone={block === "not_accepted" ? "muted" : undefined}>
            {tsp(`loc.ui.shop.sell.block.${block}`)}
          </span>
        )}
      </span>
    </li>
  );
}

interface SellConfirmProps {
  readonly ids: readonly string[];
  readonly preview: SellSelection;
  readonly submit: ShopSubmit;
  readonly inline: boolean;
  readonly onConfirm: (requestId: string) => void;
  readonly onCancel: () => void;
}

function SellConfirm({ ids, preview, submit, inline, onConfirm, onCancel }: SellConfirmProps): ReactElement {
  // 将挤掉几条回购、合计多少都取服务端预览，不在客户端算。
  const evicted = preview.evictCount;
  const facts = {
    object: tsp("loc.ui.shop.sell.confirm.object"),
    quantity: tsp("loc.ui.shop.sell.selected", { count: ids.length }),
    cost: tsp("loc.ui.shop.sell.confirm.total", { total: money("lingshi", preview.total) }),
    result: tsp("loc.ui.shop.sell.confirm.result"),
  };
  const acks = evicted > 0 ? [tsp("loc.ui.shop.sell.overflow_ack", { count: evicted })] : [];
  return (
    <ConfirmDialog title={tsp("loc.ui.shop.sell.confirm.title")} facts={facts} acknowledgements={acks} confirmLabel={tsp("loc.ui.shop.sell.confirm.ok")} inline={inline} onConfirm={onConfirm} onCancel={onCancel} {...dialogState(submit)}>
      {tsp("loc.ui.shop.sell.confirm.body")}
    </ConfirmDialog>
  );
}
