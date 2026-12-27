// NPC 商店窗口外壳（P2 界面骨架，UI-SHOP-001 商店、UI-SHOP-002 出售与回购；04_ux/02 §4.7、§3、§7；02_requirements/24 §3、§8、§9）。
// 一个窗口三个标签页：购买、出售、回购。只显示传进来的服务端视图，购买、撤销、出售、回购只报告意图（带请求 ID），
// 命令、等待与五种结果在 P2-C01 资产合同落地后接入。红名相关提示本阶段不做（P4）。
import { useState, type ReactElement } from "react";
import { tsp } from "../../../i18n/shop";
import { rememberedPosition, Tabs, Window, type WindowProps } from "../../../ui";
import { DockedBag } from "../dock/DockedBag";
import type { DockBagView } from "../dock/dock-grid";
import { DOCK } from "../dock/dock-size";
import { BuybackTab } from "./BuybackTab";
import { BuyTab } from "./BuyTab";
import { SellTab } from "./SellTab";
import { SHOP_TABS, type ShopBuybackView, type ShopBuyView, type ShopClosedReason, type ShopSellView, type ShopSubmit, type ShopTab } from "./shop-model";
import "./shop.css";
import { liveWindowHeight } from "../window-layout";

/** 商店窗口记住拖动后的位置；停靠的背包跟着它的位置摆（窗口规格 7）。 */
const MEMORY_KEY = "shop";

export interface ShopWindowProps {
  readonly phase: "loading" | "ready" | "error" | "disabled";
  readonly initialTab: ShopTab;
  /** 显示哪些页签；不给为全部三页（只有出售回购的 NPC 只给出售与回购）。 */
  readonly tabs?: readonly ShopTab[];
  /** 店主名：标题写成“商店 · 店主”；没有时只写“商店”。 */
  readonly npcName?: string;
  /** 各标签页的服务端视图；还没取到的为 null（该页显示加载中）。 */
  readonly buy: ShopBuyView | null;
  readonly sell: ShopSellView | null;
  readonly buyback: ShopBuybackView | null;
  /** 背包视图：给了就把背包作为另一扇窗口停靠在商店右侧，右键背包里的物品出售（窗口规格 7）。 */
  readonly bag?: DockBagView | null;
  /** 当前时间（毫秒），与视图里的绝对时间戳对照显示剩余时间。 */
  readonly nowMs: number;
  /** 当前这笔命令的状态（调用方按服务端结果给出）。 */
  readonly submit: ShopSubmit;
  /** 进入战斗或离开 NPC 距离：页面按禁用状态显示原因（真正关闭由世界层接入）。 */
  readonly closedReason: ShopClosedReason | null;
  readonly errorText?: string;
  readonly disabledReason?: string;
  readonly onRetry?: () => void;
  readonly initial: WindowProps["initial"];
  readonly inline?: boolean;
  readonly onClose: () => void;
  /** 切换标签页：调用方据此取对应视图。 */
  readonly onTabChange?: (tab: ShopTab) => void;
  readonly onBuy: (offerId: string, quantity: number, requestId: string) => void;
  readonly onUndo: (orderId: string, requestId: string) => void;
  readonly onSell: (instanceIds: readonly string[], requestId: string) => void;
  readonly onBuyback: (entryId: string, requestId: string) => void;
  /** 出售页所选实例变化：调用方向服务端要预览。 */
  readonly onSelectionChange?: (instanceIds: readonly string[]) => void;
  /** 出售页整份背包的预览请求失败的原因（出售页显示错误与重试，不停在加载中）。 */
  readonly sellError?: string;
  /** 出售预览失败后重试。 */
  readonly onRetryPreview?: () => void;
  /** 确认框被关闭：调用方清掉上一次命令的结果。 */
  readonly onDismiss?: () => void;
}

export function ShopWindow(props: ShopWindowProps): ReactElement {
  const title = props.npcName === undefined || props.npcName === "" ? tsp("loc.ui.shop.title") : tsp("loc.ui.shop.title_npc", { npc: props.npcName });
  const common = { title, help: tsp("loc.ui.shop.help"), initial: props.initial, memoryKey: MEMORY_KEY, widthU: DOCK.shopW, heightU: liveWindowHeight("shop", props.inline ?? false), inline: props.inline ?? false, onClose: props.onClose } as const;
  const retry = props.onRetry === undefined ? {} : { onRetry: props.onRetry };
  if (props.closedReason !== null) return <Window {...common} view="disabled" disabledReason={tsp(`loc.ui.shop.closed.${props.closedReason}`)} />;
  if (props.phase === "error") return <Window {...common} view="error" errorText={props.errorText ?? ""} {...retry} />;
  if (props.phase === "disabled") return <Window {...common} view="disabled" disabledReason={props.disabledReason ?? ""} />;
  if (props.phase === "loading") return <Window {...common} view="loading" />;
  return <ShopReady {...props} common={common} />;
}

/** 从停靠背包交给出售页的一件；seq 让同一件连着操作两次也各算一次。
 * sell：右键出售，只选它并弹确认框。pick：左键点选（UI-BAG-002 批量出售），fresh 为刚从别的页切来、只选它，否则加选或取消。 */
export interface SellFocus {
  readonly id: string;
  readonly seq: number;
  readonly mode?: "sell" | "pick";
  readonly fresh?: boolean;
}

function ShopReady(props: ShopWindowProps & { readonly common: Omit<WindowProps, "view"> & { readonly title: string } }): ReactElement {
  const [tab, setTab] = useState<ShopTab>(props.initialTab);
  const [focus, setFocus] = useState<SellFocus | null>(null);
  const change = (id: string): void => {
    const next = (props.tabs ?? SHOP_TABS).find((x) => x === id) ?? tab;
    setTab(next);
    if (next !== tab) props.onTabChange?.(next);
  };
  const [sellSelected, setSellSelected] = useState<readonly string[]>([]);
  const sellOne = (id: string): void => {
    change("sell");
    setFocus({ id, seq: (focus?.seq ?? 0) + 1 });
  };
  const pickOne = (id: string): void => {
    change("sell");
    setFocus({ id, seq: (focus?.seq ?? 0) + 1, mode: "pick", fresh: tab !== "sell" });
  };
  const onSelectionChange = (ids: readonly string[]): void => {
    setSellSelected(ids);
    props.onSelectionChange?.(ids);
  };
  // 只卖不收的商店（没有出售页）：背包物品不能交给出售页，只看不点选。
  const canSell = (props.tabs ?? SHOP_TABS).includes("sell");
  const at = rememberedPosition(MEMORY_KEY) ?? props.initial;
  const bag = props.bag ?? null;
  return (
    <>
      <Window {...props.common} view="ready">
        <ShopBody {...props} tab={tab} onTab={change} focus={focus} onSelectionChange={onSelectionChange} />
      </Window>
      {bag === null ? null : (
        <DockedBag
          title={tsp("loc.ui.shop.bag_title")}
          view={bag}
          beside={{ ...at, w: DOCK.shopW }}
          heightU={liveWindowHeight("shop", props.inline ?? false)}
          inline={props.inline ?? false}
          testId="shop-grid-bag"
          gridLabel={tsp("loc.ui.shop.bag_title")}
          movable={() => true}
          disabledReason=""
          onMove={canSell ? sellOne : () => undefined}
          {...(canSell ? { onPick: pickOne, picked: new Set(tab === "sell" ? sellSelected : []) } : {})}
          note={
            <p className="shop__bag-hint" data-testid="shop-bag-hint">
              {tsp(canSell ? "loc.ui.shop.bag_hint" : "loc.ui.shop.bag_hint_buy_only")}
            </p>
          }
        />
      )}
    </>
  );
}

interface BodyProps extends ShopWindowProps {
  readonly tab: ShopTab;
  readonly onTab: (id: string) => void;
  readonly focus: SellFocus | null;
}

function ShopBody(props: BodyProps): ReactElement {
  const { tab, onTab: change } = props;
  const ready = tab === "buy" ? props.buy !== null : tab === "sell" ? props.sell !== null : props.buyback !== null;
  const sellFailed = tab === "sell" && props.sell === null && props.sellError !== undefined;
  const retry = props.onRetryPreview === undefined ? {} : { onRetry: props.onRetryPreview };
  const state = ready ? ({ view: "ready" } as const) : sellFailed ? ({ view: "error", errorText: props.sellError ?? "", ...retry } as const) : ({ view: "loading" } as const);
  return (
    <div className="shop" data-testid="shop-tabs">
      <Tabs {...state} variant="window" tabs={(props.tabs ?? SHOP_TABS).map((id) => ({ id, label: tsp(`loc.ui.shop.tab.${id}`) }))} activeId={tab} onChange={change}>
        <TabPage {...props} tab={tab} />
      </Tabs>
      {props.buy === null ? null : (
        <p className="shop__wallet" data-testid="shop-wallet">
          {tsp("loc.ui.shop.my_wallet", { currency: tsp("loc.ui.shop.currency.lingshi"), amount: props.buy.wallet.lingshi })}
        </p>
      )}
    </div>
  );
}

function TabPage(props: BodyProps): ReactElement | null {
  const inline = props.inline ?? false;
  const dismiss = props.onDismiss === undefined ? {} : { onDismiss: props.onDismiss };
  if (props.tab === "buy") return props.buy === null ? null : <BuyTab view={props.buy} nowMs={props.nowMs} submit={props.submit} inline={inline} onBuy={props.onBuy} onUndo={props.onUndo} {...dismiss} />;
  if (props.tab === "sell") {
    const select = props.onSelectionChange === undefined ? {} : { onSelectionChange: props.onSelectionChange };
    const retry = props.onRetryPreview === undefined ? {} : { onRetryPreview: props.onRetryPreview };
    return props.sell === null ? null : <SellTab view={props.sell} submit={props.submit} inline={inline} focus={props.focus} onSell={props.onSell} {...select} {...dismiss} {...retry} />;
  }
  return props.buyback === null ? null : <BuybackTab view={props.buyback} nowMs={props.nowMs} submit={props.submit} inline={inline} onBuyback={props.onBuyback} {...dismiss} />;
}
