// 背包窗口（UI-BAG-001，04_ux/02 §4.4、§7；窗口规格 2–6）：一行工具条（容量 | 分类筛选 | 搜索、整理），
// 10 列格子区，满格提示与两个合法下一步。只显示服务端视图；移动、拆分、使用等走资产命令（P2-C03）。
import { useState, type ReactElement, type ReactNode } from "react";
import { tb } from "../../../i18n/bag";
import { Button, IconButton, ItemHoverTip, ItemSlot, SlotGrid, Window, type SlotItem, type WindowProps } from "../../../ui";
import { BAG_GRID, DOCK } from "../dock/dock-size";
import { Capacity, FilterToolbar } from "../dock/dock-toolbar";
import "../dock/dock.css";
import { liveWindowHeight } from "../window-layout";
import { useBagActions, type BagActions } from "./BagActions";
import type { BagOps } from "./bag-ops";
import { BagFilters, filterSummary } from "./BagFilters";
import { filterBag, isFiltering, isFull, NO_FILTER, type BagCategory, type BagFilter, type BagItem, type BagView } from "./bag-model";
import "./bag.css";

/** 背包记住拖动后的位置（窗口规格 7）。 */
const MEMORY_KEY = "bag";

export interface BagWindowProps {
  readonly phase: "loading" | "ready" | "error" | "disabled";
  readonly bag: BagView | null;
  readonly errorText?: string;
  readonly disabledReason?: string;
  readonly onRetry?: () => void;
  readonly initial: WindowProps["initial"];
  readonly inline?: boolean;
  readonly onClose: () => void;
  readonly onGoWarehouse: () => void;
  /** “去仓库”禁用（仓库只能在 NPC 处打开、现在没有从 NPC 打开的仓库，P2-C14）：按钮写“到仓库 NPC 处存取”。不给为可用。 */
  readonly goWarehouseBlocked?: boolean | undefined;
  readonly onGoSell: () => void;
  /** 没有可出售的商店（出售要去商店 NPC 处）：“去出售”禁用并写原因（P2-C03）。 */
  readonly goSellBlocked?: boolean | undefined;
  /** 悬停装备或兽魂实例时报一次（世界层据此向服务端取对比，P2-C04）。 */
  readonly onItemHover?: ((instanceId: string) => void) | undefined;
  /** 右键“查看详情”打开装备或兽魂实例的详情时报一次，调用方发 asset.instance.inspected（P2-C03）。 */
  readonly onInspect?: ((instanceId: string) => void) | undefined;
  /** 奖励暂存区（UI-MAIL-002，入口临时放在背包页，P5 移到邮件页）；Connected 包装给，不给则不显示。 */
  readonly staging?: ReactNode;
  /** 物品操作（P2-C03）：不给则背包只读（没有菜单、拖放、整理）。 */
  readonly ops?: BagOps | undefined;
  /** 悬停了某件物品（清除它的“新获得”）。 */
  readonly onItemSeen?: (instanceId: string) => void;
  /** 打开了某个品类页签（清除这个品类的“新获得”）。 */
  readonly onCategorySeen?: (category: BagCategory) => void;
  /** 灵石余额（底部货币栏，服务端钱包视图）；不给不显示。 */
  readonly lingshi?: bigint;
  /** 自己当前的境界节点（“只看能穿的”筛选用，ISS-357）；不知道时不给，按 0。 */
  readonly selfNode?: number | null | undefined;
}

const AMOUNT = new Intl.NumberFormat("zh-CN");

export function BagWindow(props: BagWindowProps): ReactElement {
  const common = {
    title: tb("loc.ui.bag.title"),
    help: tb("loc.ui.bag.help"),
    initial: props.initial,
    memoryKey: MEMORY_KEY,
    widthU: DOCK.bagW,
    heightU: liveWindowHeight("bag", props.inline ?? false),
    inline: props.inline ?? false,
    onClose: props.onClose,
  } as const;
  const retry = props.onRetry === undefined ? {} : { onRetry: props.onRetry };
  if (props.phase === "error") return <Window {...common} view="error" errorText={props.errorText ?? ""} {...retry} />;
  if (props.phase === "disabled") return <Window {...common} view="disabled" disabledReason={props.disabledReason ?? ""} />;
  if (props.phase === "loading" || props.bag === null) return <Window {...common} view="loading" />;
  return (
    <Window {...common} view="ready">
      <BagBody
        bag={props.bag}
        onGoWarehouse={props.onGoWarehouse}
        goWarehouseBlocked={props.goWarehouseBlocked}
        onGoSell={props.onGoSell}
        goSellBlocked={props.goSellBlocked}
        onInspect={props.onInspect}
        onItemHover={props.onItemHover}
        staging={props.staging}
        ops={props.ops}
        onItemSeen={props.onItemSeen}
        onCategorySeen={props.onCategorySeen}
        selfNode={props.selfNode ?? 0}
      />
      {props.lingshi === undefined ? null : (
        <p className="bag__wallet" data-testid="bag-wallet">
          {tb("loc.ui.bag.wallet.lingshi", { amount: AMOUNT.format(props.lingshi) })}
        </p>
      )}
    </Window>
  );
}

interface BodyProps {
  readonly bag: BagView;
  readonly onGoWarehouse: () => void;
  readonly goWarehouseBlocked: boolean | undefined;
  readonly onGoSell: () => void;
  readonly goSellBlocked: boolean | undefined;
  readonly onInspect: ((instanceId: string) => void) | undefined;
  readonly onItemHover: ((instanceId: string) => void) | undefined;
  readonly staging: ReactNode;
  readonly ops: BagOps | undefined;
  readonly onItemSeen: ((instanceId: string) => void) | undefined;
  readonly onCategorySeen: ((category: BagCategory) => void) | undefined;
  readonly selfNode: number;
}

function BagBody(props: BodyProps): ReactElement {
  // 服务端还没建背包（容量 0、空 ID，P2-B04）：显示空状态，不画 0 个格子、不报已满。
  if (props.bag.capacity.total === 0) {
    return (
      <div className="bag" data-screen="UI-BAG-001" data-bag-state="unavailable">
        {props.staging}
        <p className="bag__note" data-testid="bag-unavailable">
          {tb("loc.ui.bag.unavailable")}
        </p>
      </div>
    );
  }
  return <BagContent {...props} />;
}

function BagContent({ bag, onGoWarehouse, goWarehouseBlocked, onGoSell, goSellBlocked, onInspect, onItemHover, staging, ops, onItemSeen, onCategorySeen, selfNode }: BodyProps): ReactElement {
  const [filter, setFilter] = useState<BagFilter>(NO_FILTER);
  const firstEmpty = bag.items.length === 0;
  const actions = useBagActions(bag, ops, onInspect);
  const onFilter = (next: BagFilter): void => {
    setFilter(next);
    if (next.category !== filter.category && next.category !== "all") onCategorySeen?.(next.category);
  };
  const sortBusy = ops !== undefined && (ops.sortState.state === "pending" || ops.sortState.state === "disabled");
  return (
    <div className="bag" data-screen="UI-BAG-001" data-bag-state={firstEmpty ? "empty" : "ready"}>
      <FilterToolbar capacity={<Capacity capacity={bag.capacity} testId="bag-capacity" showExpand />} filter={filter} onFilter={onFilter} searchable>
        {ops === undefined ? <></> : <IconButton icon="sort" label={tb("loc.ui.bag.sort")} onPress={ops.onSort} disabled={sortBusy} />}
      </FilterToolbar>
      <BagFilters items={bag.items} filter={filter} onFilter={onFilter} />
      {actions.hint !== null ? <Notice text={actions.hint} onDismiss={actions.clearHint} /> : ops?.notice == null ? null : <Notice text={ops.notice} onDismiss={ops.onDismissNotice} />}
      {ops?.sortState.state === "error" ? (
        <p className="bag__note" role="alert">
          {ops.sortState.errorText}
        </p>
      ) : null}
      {/* 整理不可用的原因（如连接中断）就地写出，图标按钮本身只有名称（窗口规格 6）。 */}
      {ops?.sortState.state === "disabled" ? <p className="bag__note">{ops.sortState.disabledReason}</p> : null}
      {isFull(bag.capacity) ? <FullNotice onGoWarehouse={onGoWarehouse} goWarehouseBlocked={goWarehouseBlocked} onGoSell={onGoSell} goSellBlocked={goSellBlocked} /> : null}
      {staging}
      {firstEmpty ? (
        <p className="bag__note" data-testid="bag-first-empty">
          {tb("loc.ui.bag.first_empty")}
        </p>
      ) : null}
      <Grid bag={bag} filter={filter} selfNode={selfNode} actions={actions} onClear={() => setFilter(NO_FILTER)} onItemSeen={onItemSeen} onItemHover={onItemHover} />
      {actions.overlay}
    </div>
  );
}

function FullNotice({ onGoWarehouse, goWarehouseBlocked, onGoSell, goSellBlocked }: Pick<BodyProps, "onGoWarehouse" | "goWarehouseBlocked" | "onGoSell" | "goSellBlocked">): ReactElement {
  return (
    <div className="bag__full" role="status" data-testid="bag-full">
      <span className="bag__full-text">{tb("loc.ui.bag.full")}</span>
      <span className="bag__full-actions">
        {goWarehouseBlocked !== true ? (
          <Button label={tb("loc.ui.bag.go_warehouse")} state="idle" variant="secondary" onPress={onGoWarehouse} />
        ) : (
          <Button label={tb("loc.ui.bag.go_warehouse")} state="disabled" disabledReason={tb("loc.ui.bag.go_warehouse_npc")} variant="secondary" onPress={onGoWarehouse} />
        )}
        {goSellBlocked !== true ? (
          <Button label={tb("loc.ui.bag.go_sell")} state="idle" variant="secondary" onPress={onGoSell} />
        ) : (
          <Button label={tb("loc.ui.bag.go_sell")} state="disabled" disabledReason={tb("loc.ui.bag.go_sell_npc")} variant="secondary" onPress={onGoSell} />
        )}
      </span>
    </div>
  );
}


interface GridProps {
  readonly bag: BagView;
  readonly filter: BagFilter;
  readonly selfNode: number;
  readonly actions: BagActions;
  readonly onClear: () => void;
  readonly onItemSeen: ((instanceId: string) => void) | undefined;
  readonly onItemHover: ((instanceId: string) => void) | undefined;
}

/** 悬停一格要做的事：新物品标为看过；装备与兽魂实例报给世界层取对比。都没有时不挂。 */
function hoverOf(item: BagItem, onItemSeen: GridProps["onItemSeen"], onItemHover: GridProps["onItemHover"]): { onHover?: () => void } {
  const seen = item.isNew === true && onItemSeen !== undefined;
  const instance = (item.category === "equipment" || item.category === "soul") && onItemHover !== undefined;
  if (!seen && !instance) return {};
  return {
    onHover: () => {
      if (seen) onItemSeen(item.instanceId);
      if (instance) onItemHover(item.instanceId);
    },
  };
}

function Grid({ bag, filter, selfNode, actions, onClear, onItemSeen, onItemHover }: GridProps): ReactElement {
  // 单击只选中（高亮），看详情靠悬停提示、操作靠右键菜单（总指挥 2026-12-16）。
  const [selected, setSelected] = useState<string | null>(null);
  const filtering = isFiltering(filter);
  const shown = filterBag(bag.items, filter, selfNode);
  if (filtering && shown.length === 0) {
    return (
      <div className="bag__filter-empty" data-testid="bag-filter-empty">
        <span>{tb("loc.ui.bag.filter_empty", { filter: filterSummary(filter) })}</span>
        <Button label={tb("loc.ui.bag.clear_filter")} state="idle" variant="secondary" onPress={onClear} />
      </div>
    );
  }
  // 筛选中只列命中的物品；不筛选时补满空格，让格数等于总容量。服务端给了格位号就按格位摆放，空格才有确切的落点。
  const cells = filtering ? shown.map((item) => ({ item, slot: null })) : layoutCells(shown, bag.capacity.total);
  return (
    <div className="bag__grid" data-testid="bag-grid">
      <SlotGrid cols={BAG_GRID.cols} rows={BAG_GRID.rows} label={tb("loc.ui.bag.grid")}>
        {cells.map((c) =>
          c.item === null ? (
            <ItemSlot key={`blank-${c.slot}`} view="empty" {...actions.forBlank(c.slot)} />
          ) : (
            <ItemHoverTip key={c.item.instanceId} tip={c.item.tip}>
              <span className="bag__cell" data-item-id={c.item.instanceId} data-selected={c.item.instanceId === selected ? true : undefined}>
                <ItemSlot
                  view="ready"
                  item={slotItem(c.item)}
                  {...(c.item.iconId === undefined ? {} : { iconId: c.item.iconId })}
                  placeholder={{ category: c.item.category, name: c.item.name }}
                  {...(c.item.templateId === undefined
                    ? {}
                    : {
                        dragItem: {
                          templateId: c.item.templateId,
                          category: c.item.category,
                        },
                      })}
                  {...actions.forItem(c.item)}
                  onPress={() => setSelected(c.item.instanceId)}
                  {...hoverOf(c.item, onItemSeen, onItemHover)}
                />
              </span>
            </ItemHoverTip>
          ),
        )}
      </SlotGrid>
    </div>
  );
}

type Cell = { readonly item: BagItem; readonly slot: number | null } | { readonly item: null; readonly slot: number };

/** 按服务端格位号摆放物品；没给格位号的旧数据按顺序紧凑排，空格补到总容量。 */
function layoutCells(items: readonly BagItem[], total: number): Cell[] {
  if (!items.every((i) => i.slot !== undefined && i.slot < total)) {
    return [...items.map((item): Cell => ({ item, slot: null })), ...Array.from({ length: Math.max(0, total - items.length) }, (_, i): Cell => ({ item: null, slot: items.length + i }))];
  }
  const bySlot = new Map(items.map((i) => [i.slot, i]));
  return Array.from({ length: total }, (_, slot): Cell => {
    const item = bySlot.get(slot);
    return item === undefined ? { item: null, slot } : { item, slot };
  });
}

function Notice({ text, onDismiss }: { readonly text: string; readonly onDismiss: () => void }): ReactElement {
  return (
    <div className="bag__notice" role="alert" data-testid="bag-notice">
      <span>{text}</span>
      <Button label={tb("loc.ui.bag.notice_dismiss")} state="idle" variant="secondary" hideNote onPress={onDismiss} />
    </div>
  );
}

const slotItem = (i: BagItem): SlotItem => ({
  name: i.name,
  quality: i.quality,
  unnamed: i.unnamed === true,
  ...(i.tier === undefined ? {} : { tier: i.tier }),
  count: i.count,
  bound: i.bound,
  locked: i.locked,
  pending: i.pending === true,
  isNew: i.isNew === true,
  ...(i.cooldown === undefined ? {} : { cooldown: i.cooldown }),
});
