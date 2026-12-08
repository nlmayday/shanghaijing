// 背包窗口外壳（P2 界面骨架，UI-BAG-001，04_ux/02 §4.4、§7）：容量与来源拆分、品类与搜索筛选、格子网格、
// 满格提示与两个合法下一步。只显示传进来的服务端视图；移动、拆分、使用等资产命令在 P2-C03 接入。
import { useState, type ReactElement, type ReactNode } from "react";
import { tb } from "../../../i18n/bag";
import { realmNodeLabel } from "../../../i18n/realm";
import { Button, Icon, ItemSlot, Tabs, Window, type SlotItem, type WindowProps } from "../../../ui";
import { WINDOW_SIZE } from "../window-layout";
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
  readonly onGoSell: () => void;
  /** 奖励暂存区（UI-MAIL-002，入口临时放在背包页，P5 移到邮件页）；Connected 包装给，不给则不显示。 */
  readonly staging?: ReactNode;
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
      <BagBody bag={props.bag} onGoWarehouse={props.onGoWarehouse} onGoSell={props.onGoSell} staging={props.staging} onItemSeen={props.onItemSeen} onCategorySeen={props.onCategorySeen} />
    </Window>
  );
}

interface BodyProps {
  readonly bag: BagView;
  readonly onGoWarehouse: () => void;
  readonly onGoSell: () => void;
  readonly staging: ReactNode;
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

function BagContent({ bag, onGoWarehouse, onGoSell, staging, onItemSeen, onCategorySeen }: BodyProps): ReactElement {
  const [filter, setFilter] = useState<BagFilter>(NO_FILTER);
  const tabs = [{ id: "all", label: tb("loc.ui.bag.category.all") }, ...BAG_CATEGORIES.map((c) => ({ id: c, label: tb(`loc.ui.bag.category.${c}`) }))];
  const firstEmpty = bag.items.length === 0;
  return (
    <div className="bag" data-screen="UI-BAG-001" data-bag-state={firstEmpty ? "empty" : "ready"}>
      <Capacity capacity={bag.capacity} />
      {isFull(bag.capacity) ? <FullNotice onGoWarehouse={onGoWarehouse} onGoSell={onGoSell} /> : null}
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
        <Grid bag={bag} filter={filter} onClear={() => setFilter(NO_FILTER)} onItemSeen={onItemSeen} />
      </Tabs>
    </div>
  );
}

/** 容量压成一行：“46/70 · 基础 60 + 突破 10 · 下次扩容 金丹初期”；“成就不提供背包容量”放进悬停提示（总指挥 2026-12-02）。 */
function Capacity({ capacity }: { readonly capacity: BagCapacity }): ReactElement {
  const node = capacity.nextFreeExpandNode;
  return (
    <div className="bag__capacity" data-testid="bag-capacity" data-full={isFull(capacity) ? true : undefined} title={tb("loc.ui.bag.no_achievement_capacity")}>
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
          {node === null ? tb("loc.ui.bag.next_expand_none") : tb("loc.ui.bag.next_expand", { node: realmNodeLabel(node) })}
        </span>
      )}
    </div>
  );
}

function FullNotice({ onGoWarehouse, onGoSell }: Pick<BodyProps, "onGoWarehouse" | "onGoSell">): ReactElement {
  return (
    <div className="bag__full" role="status" data-testid="bag-full">
      <span className="bag__full-text">{tb("loc.ui.bag.full")}</span>
      <span className="bag__full-actions">
        <Button label={tb("loc.ui.bag.go_warehouse")} state="idle" variant="secondary" onPress={onGoWarehouse} />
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
  readonly onClear: () => void;
  readonly onItemSeen: ((instanceId: string) => void) | undefined;
}

function Grid({ bag, filter, onClear, onItemSeen }: GridProps): ReactElement {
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
  // 筛选中只列命中的物品；不筛选时补满空格，让格数等于总容量。
  const blanks = filtering ? 0 : Math.max(0, bag.capacity.total - shown.length);
  return (
    <div className="bag__grid" role="group" aria-label={tb("loc.ui.bag.grid")} data-testid="bag-grid">
      {shown.map((item) => (
        <ItemSlot
          key={item.instanceId}
          view="ready"
          item={slotItem(item)}
          icon={item.iconId === undefined ? undefined : <Icon id={item.iconId} label={item.name} />}
          {...(item.isNew === true && onItemSeen !== undefined ? { onHover: () => onItemSeen(item.instanceId) } : {})}
        />
      ))}
      {Array.from({ length: blanks }, (_, i) => (
        <ItemSlot key={`blank-${i}`} view="empty" />
      ))}
    </div>
  );
}

const slotItem = (i: BagItem): SlotItem => ({ name: i.name, quality: i.quality, unnamed: i.unnamed === true, count: i.count, bound: i.bound, locked: i.locked, pending: i.pending === true, isNew: i.isNew === true });
