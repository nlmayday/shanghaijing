// 背包窗口外壳（P2 界面骨架，UI-BAG-001，04_ux/02 §4.4、§7）：容量与来源拆分、品类与搜索筛选、格子网格、
// 满格提示与两个合法下一步。只显示传进来的服务端视图；移动、拆分、使用等资产命令在 P2-C03 接入。
import { useState, type ReactElement, type ReactNode } from "react";
import { tb } from "../../../i18n/bag";
import { realmNodeLabel } from "../../../i18n/realm";
import { Button, ItemHoverTip, ItemSlot, ItemTipCard, Tabs, Window, type SlotItem, type WindowProps } from "../../../ui";
import { WINDOW_SIZE } from "../window-layout";
import { useBagActions, type BagActions } from "./BagActions";
import type { BagOps } from "./bag-ops";
import { BAG_CATEGORIES, filterBag, isFiltering, isFull, NO_FILTER, type BagCapacity, type BagCategory, type BagFilter, type BagItem, type BagView } from "./bag-model";
import "./bag.css";

/** 窗口尺寸（设计单位）：默认落点按它避开 HUD；格子区在窗口里滚动。 */
const SIZE = WINDOW_SIZE.bag;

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
  /** 奖励暂存区（UI-MAIL-002，入口临时放在背包页，P5 移到邮件页）；Connected 包装给，不给则不显示。 */
  readonly staging?: ReactNode;
  /** 物品操作（P2-C03）：不给则背包只读（没有菜单、拖放、整理）。 */
  readonly ops?: BagOps | undefined;
  /** 悬停了某件物品（清除它的“新获得”）。 */
  readonly onItemSeen?: (instanceId: string) => void;
  /** 打开了某个品类页签（清除这个品类的“新获得”）。 */
  readonly onCategorySeen?: (category: BagCategory) => void;
}

export function BagWindow(props: BagWindowProps): ReactElement {
  const common = { title: tb("loc.ui.bag.title"), initial: props.initial, widthU: SIZE.w, heightU: SIZE.h, inline: props.inline ?? false, onClose: props.onClose } as const;
  const retry = props.onRetry === undefined ? {} : { onRetry: props.onRetry };
  if (props.phase === "error") return <Window {...common} view="error" errorText={props.errorText ?? ""} {...retry} />;
  if (props.phase === "disabled") return <Window {...common} view="disabled" disabledReason={props.disabledReason ?? ""} />;
  if (props.phase === "loading" || props.bag === null) return <Window {...common} view="loading" />;
  return (
    <Window {...common} view="ready">
      <BagBody bag={props.bag} onGoWarehouse={props.onGoWarehouse} goWarehouseBlocked={props.goWarehouseBlocked} onGoSell={props.onGoSell} staging={props.staging} ops={props.ops} onItemSeen={props.onItemSeen} onCategorySeen={props.onCategorySeen} />
    </Window>
  );
}

interface BodyProps {
  readonly bag: BagView;
  readonly onGoWarehouse: () => void;
  readonly goWarehouseBlocked: boolean | undefined;
  readonly onGoSell: () => void;
  readonly staging: ReactNode;
  readonly ops: BagOps | undefined;
  readonly onItemSeen: ((instanceId: string) => void) | undefined;
  readonly onCategorySeen: ((category: BagCategory) => void) | undefined;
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

function BagContent({ bag, onGoWarehouse, goWarehouseBlocked, onGoSell, staging, ops, onItemSeen, onCategorySeen }: BodyProps): ReactElement {
  const [filter, setFilter] = useState<BagFilter>(NO_FILTER);
  const tabs = [{ id: "all", label: tb("loc.ui.bag.category.all") }, ...BAG_CATEGORIES.map((c) => ({ id: c, label: tb(`loc.ui.bag.category.${c}`) }))];
  const firstEmpty = bag.items.length === 0;
  const actions = useBagActions(bag, ops);
  const [selected, setSelected] = useState<string | null>(null);
  return (
    <div className="bag" data-screen="UI-BAG-001" data-bag-state={firstEmpty ? "empty" : "ready"}>
      <Capacity capacity={bag.capacity} />
      {actions.hint !== null ? <Notice text={actions.hint} onDismiss={actions.clearHint} /> : ops?.notice == null ? null : <Notice text={ops.notice} onDismiss={ops.onDismissNotice} />}
      {isFull(bag.capacity) ? <FullNotice onGoWarehouse={onGoWarehouse} goWarehouseBlocked={goWarehouseBlocked} onGoSell={onGoSell} /> : null}
      {staging}
      <Tabs
        view="ready"
        tabs={tabs}
        activeId={filter.category}
        onChange={(id) => {
          const category = id as BagFilter["category"];
          setFilter({ ...filter, category });
          if (category !== "all") onCategorySeen?.(category);
        }}
        barExtra={<input className="bag__search" type="search" aria-label={tb("loc.ui.bag.search")} placeholder={tb("loc.ui.bag.search")} title={tb("loc.ui.bag.search_hint")} value={filter.search} onChange={(e) => setFilter({ ...filter, search: e.target.value })} />}
      >
        {firstEmpty ? (
          <p className="bag__note" data-testid="bag-first-empty">
            {tb("loc.ui.bag.first_empty")}
          </p>
        ) : null}
        <Grid bag={bag} filter={filter} actions={actions} onClear={() => setFilter(NO_FILTER)} onItemSeen={onItemSeen} selected={selected} onSelect={setSelected} />
      </Tabs>
      <Detail item={bag.items.find((i) => i.instanceId === selected)} />
      {/* 整理放在格子下方（不和一行容量挤在一起，容量行在 1280×720 下会被截断）。 */}
      {ops === undefined ? null : (
        <div className="bag__footer">
          <Button {...ops.sortState} label={tb("loc.ui.bag.sort")} variant="secondary" onPress={ops.onSort} />
        </div>
      )}
      {actions.overlay}
    </div>
  );
}

/** 容量压成一行：“46/70 · 基础 60 + 突破 10 · 下次扩容 金丹初期”；“成就不提供背包容量”放进悬停提示（总指挥 2026-12-02）。 */
function Capacity({ capacity }: { readonly capacity: BagCapacity }): ReactElement {
  const node = capacity.nextFreeExpandNode;
  const used = tb("loc.ui.bag.capacity", { used: capacity.used, total: capacity.total });
  const sources = capacity.sources.map((s) => tb(`loc.ui.bag.source.${s.kind}`, { slots: s.slots })).join(tb("loc.ui.bag.source_plus"));
  const expand = node === undefined ? null : node === null ? tb("loc.ui.bag.next_expand_none") : tb("loc.ui.bag.next_expand", { node: realmNodeLabel(node) });
  // 一行放不下时末尾省略，悬停提示给整行全文（总指挥 2026-12-08；“成就不提供容量”是设计口径，2026-12-14 去掉）。
  const title = [used, sources, expand].filter((p) => p !== null && p !== "").join(" · ");
  return (
    <div className="bag__capacity" data-testid="bag-capacity" data-full={isFull(capacity) ? true : undefined} title={title}>
      <span className="bag__used">{tb("loc.ui.bag.capacity", { used: capacity.used, total: capacity.total })}</span>
      <span className="bag__sources">
        {capacity.sources.map((s, i) => (
          <span key={s.kind} className="bag__source" data-source={s.kind}>
            {i > 0 ? tb("loc.ui.bag.source_plus") : null}
            {tb(`loc.ui.bag.source.${s.kind}`, { slots: s.slots })}
          </span>
        ))}
      </span>
      {node === undefined ? null : (
        <span className="bag__expand" data-testid="bag-next-expand">
          {expand}
        </span>
      )}
    </div>
  );
}

function FullNotice({ onGoWarehouse, goWarehouseBlocked, onGoSell }: Pick<BodyProps, "onGoWarehouse" | "goWarehouseBlocked" | "onGoSell">): ReactElement {
  return (
    <div className="bag__full" role="status" data-testid="bag-full">
      <span className="bag__full-text">{tb("loc.ui.bag.full")}</span>
      <span className="bag__full-actions">
        {goWarehouseBlocked !== true ? (
          <Button label={tb("loc.ui.bag.go_warehouse")} state="idle" variant="secondary" onPress={onGoWarehouse} />
        ) : (
          <Button label={tb("loc.ui.bag.go_warehouse")} state="disabled" disabledReason={tb("loc.ui.bag.go_warehouse_npc")} variant="secondary" onPress={onGoWarehouse} />
        )}
        <Button label={tb("loc.ui.bag.go_sell")} state="idle" variant="secondary" onPress={onGoSell} />
      </span>
    </div>
  );
}

function filterText(f: BagFilter): string {
  const category = tb(`loc.ui.bag.category.${f.category}`);
  const text = f.search.trim();
  return text === "" ? category : tb("loc.ui.bag.filter_search", { category, text });
}

interface GridProps {
  readonly bag: BagView;
  readonly filter: BagFilter;
  readonly actions: BagActions;
  readonly onClear: () => void;
  readonly onItemSeen: ((instanceId: string) => void) | undefined;
  readonly selected: string | null;
  readonly onSelect: (instanceId: string) => void;
}

function Grid({ bag, filter, actions, onClear, onItemSeen, selected, onSelect }: GridProps): ReactElement {
  const filtering = isFiltering(filter);
  const shown = filterBag(bag.items, filter);
  if (filtering && shown.length === 0) {
    return (
      <div className="bag__filter-empty" data-testid="bag-filter-empty">
        <span>{tb("loc.ui.bag.filter_empty", { filter: filterText(filter) })}</span>
        <Button label={tb("loc.ui.bag.clear_filter")} state="idle" variant="secondary" onPress={onClear} />
      </div>
    );
  }
  // 筛选中只列命中的物品；不筛选时补满空格，让格数等于总容量。服务端给了格位号就按格位摆放，空格才有确切的落点。
  const cells = filtering ? shown.map((item) => ({ item, slot: null })) : layoutCells(shown, bag.capacity.total);
  return (
    <div className="bag__grid" role="group" aria-label={tb("loc.ui.bag.grid")} data-testid="bag-grid">
      {cells.map((c) =>
        c.item === null ? (
          <ItemSlot key={`blank-${c.slot}`} view="empty" {...actions.forBlank(c.slot)} />
        ) : (
          <ItemHoverTip key={c.item.instanceId} tip={c.item.tip}>
            <span className="bag__cell" data-selected={c.item.instanceId === selected ? true : undefined}>
              <ItemSlot
                view="ready"
                item={slotItem(c.item)}
                {...(c.item.iconId === undefined ? {} : { iconId: c.item.iconId })}
                placeholder={{ category: c.item.category, name: c.item.name }}
                {...(c.item.templateId === undefined ? {} : { dragItem: { templateId: c.item.templateId, category: c.item.category } })}
                {...actions.forItem(c.item)}
                onPress={() => onSelect(c.item.instanceId)}
                {...(c.item.isNew === true && onItemSeen !== undefined ? { onHover: () => onItemSeen(c.item.instanceId) } : {})}
              />
            </span>
          </ItemHoverTip>
        ),
      )}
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

/** 选中物品的详情（单击选中，P2-C02 接线）：与悬停提示同一份内容；装备未穿戴时带同部位对比。 */
function Detail({ item }: { readonly item: BagItem | undefined }): ReactElement {
  return (
    <section className="bag__detail" data-testid="bag-detail" aria-label={tb("loc.ui.bag.detail")}>
      {item?.tip === undefined ? <p className="bag__note">{tb("loc.ui.bag.detail_hint")}</p> : <ItemTipCard tip={item.tip} />}
    </section>
  );
}

function Notice({ text, onDismiss }: { readonly text: string; readonly onDismiss: () => void }): ReactElement {
  return (
    <div className="bag__notice" role="alert" data-testid="bag-notice">
      <span>{text}</span>
      <Button label={tb("loc.ui.bag.notice_dismiss")} state="idle" variant="secondary" hideNote onPress={onDismiss} />
    </div>
  );
}

const slotItem = (i: BagItem): SlotItem => ({ name: i.name, quality: i.quality, unnamed: i.unnamed === true, ...(i.tier === undefined ? {} : { tier: i.tier }), count: i.count, bound: i.bound, locked: i.locked, pending: i.pending === true, isNew: i.isNew === true, ...(i.cooldown === undefined ? {} : { cooldown: i.cooldown }) });
