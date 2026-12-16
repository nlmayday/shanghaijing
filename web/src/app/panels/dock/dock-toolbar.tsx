// 停靠窗口对的工具条（窗口规格 4）：容量写成“4/140”、来源明细在悬停提示里；中间分类筛选；右边搜索与其他图标按钮。
import { useState, type ReactElement } from "react";
import { realmNodeLabel } from "../../../i18n/realm";
import { tw } from "../../../i18n/warehouse";
import { IconButton, SegmentFilter, WindowToolbar } from "../../../ui";
import { Tooltip } from "../../../ui/Tooltip";
import { BAG_CATEGORIES, type BagCapacity, type BagFilter } from "../bag/bag-model";

export interface FilterToolbarProps {
  readonly capacity: ReactElement;
  readonly filter: BagFilter;
  readonly onFilter: (f: BagFilter) => void;
  readonly searchable: boolean;
  readonly children?: ReactElement;
}

const CATEGORY_OPTIONS = (): { id: string; label: string }[] => [{ id: "all", label: tw("loc.ui.wh.category.all") }, ...BAG_CATEGORIES.map((c) => ({ id: c, label: tw(`loc.ui.wh.category.${c}`) }))];

/** 一行工具条（规格 4）：容量 | 分类筛选 | 搜索（按下后在工具条里展开输入框）与整理。 */
export function FilterToolbar({ capacity, filter, onFilter, searchable, children }: FilterToolbarProps): ReactElement {
  const [searching, setSearching] = useState(false);
  const segment = <SegmentFilter label={tw("loc.ui.wh.category_label")} options={CATEGORY_OPTIONS()} active={filter.category} onChange={(id) => onFilter({ ...filter, category: id as BagFilter["category"] })} />;
  return (
    <WindowToolbar info={capacity} filter={segment}>
      {searchable && searching ? (
        <input className="ui-win-search" type="search" aria-label={tw("loc.ui.wh.search_hint")} placeholder={tw("loc.ui.wh.search_hint")} value={filter.search} autoFocus onChange={(e) => onFilter({ ...filter, search: e.target.value })} />
      ) : null}
      {searchable ? <IconButton icon="search" label={tw("loc.ui.wh.search")} pressed={searching} onPress={() => setSearching(!searching)} /> : <></>}
      {children ?? <></>}
    </WindowToolbar>
  );
}

export interface CapacityProps {
  readonly capacity: BagCapacity;
  readonly testId?: string;
  /** 下一次免费扩容只对角色仓库与背包有意义（账号仓库只有基础与付费扩展）。 */
  readonly showExpand: boolean;
}

/** 容量写成“4/140”，来源明细与下一次扩容放进悬停提示（规格 4）。 */
export function Capacity({ capacity, testId, showExpand }: CapacityProps): ReactElement {
  const node = capacity.nextFreeExpandNode;
  const detail = (
    <span className="dock__cap-detail">
      {capacity.sources.map((s) => (
        <span key={s.kind} data-source={s.kind}>
          {tw(`loc.ui.wh.source.${s.kind}`, { slots: s.slots })}
        </span>
      ))}
      {showExpand && node !== undefined ? <span>{node === null ? tw("loc.ui.wh.next_expand_none") : tw("loc.ui.wh.next_expand", { node: realmNodeLabel(node) })}</span> : null}
    </span>
  );
  return (
    <Tooltip content={detail}>
      <span className="dock__used" data-testid={testId} data-full={capacity.used >= capacity.total ? true : undefined}>
        {tw("loc.ui.wh.capacity_short", { used: capacity.used, total: capacity.total })}
      </span>
    </Tooltip>
  );
}
