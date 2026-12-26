// 背包工具条下一行的细筛（P2-C03，04_ux/02 UI-BAG-001）：品阶、阶数、绑定。只改显示，不改实例位置。
// 阶数选项取背包里实际有的阶（堆叠与装备实例都带 realm_tier）。等级按穿戴所需境界节点、选项显示境界名，
// 另有快捷开关“只看能穿的”（所需节点不高于当前节点）：ISS-357 总指挥裁定（2026-12-27）。
import type { ReactElement } from "react";
import { t } from "../../../i18n";
import { tb } from "../../../i18n/bag";
import { realmNodeLabel } from "../../../i18n/realm";
import { Checkbox, type QualityId } from "../../../ui";
import { levelsOf, tiersOf, type BagFilter, type BagItem } from "./bag-model";

const QUALITIES: readonly QualityId[] = ["fan", "ling", "bao", "xian", "shen"];
const BOUND: readonly NonNullable<BagFilter["bound"]>[] = ["all", "bound", "unbound"];

export interface BagFiltersProps {
  readonly items: readonly BagItem[];
  readonly filter: BagFilter;
  readonly onFilter: (f: BagFilter) => void;
}

interface Option {
  readonly value: string;
  readonly label: string;
}

function Select({ label, value, options, onChange }: { readonly label: string; readonly value: string; readonly options: readonly Option[]; readonly onChange: (v: string) => void }): ReactElement {
  return (
    <select className="bag__filter-select" aria-label={label} value={value} onChange={(e) => onChange(e.target.value)}>
      {options.map((o) => (
        <option key={o.value} value={o.value}>
          {o.label}
        </option>
      ))}
    </select>
  );
}

export function BagFilters({ items, filter, onFilter }: BagFiltersProps): ReactElement {
  const all: Option = { value: "all", label: tb("loc.ui.bag.filter.all") };
  const qualities = [{ ...all, label: tb("loc.ui.bag.filter.quality_all") }, ...QUALITIES.map((q) => ({ value: q, label: t(`loc.ui.quality.${q}`) }))];
  const tiers = [{ ...all, label: tb("loc.ui.bag.filter.tier_all") }, ...tiersOf(items).map((t) => ({ value: String(t), label: tb("loc.ui.bag.filter.tier_n", { tier: t }) }))];
  const bound = BOUND.map((b) => ({ value: b, label: tb(`loc.ui.bag.filter.bound.${b}`) }));
  const levels = [{ ...all, label: tb("loc.ui.bag.filter.level_all") }, ...levelsOf(items).map((n) => ({ value: String(n), label: realmNodeLabel(n) }))];
  return (
    <div className="bag__filters" data-testid="bag-filters">
      <Select label={tb("loc.ui.bag.filter.quality")} value={filter.quality ?? "all"} options={qualities} onChange={(v) => onFilter({ ...filter, quality: v as QualityId | "all" })} />
      <Select label={tb("loc.ui.bag.filter.tier")} value={String(filter.tier ?? "all")} options={tiers} onChange={(v) => onFilter({ ...filter, tier: v === "all" ? "all" : Number(v) })} />
      <Select label={tb("loc.ui.bag.filter.level")} value={String(filter.level ?? "all")} options={levels} onChange={(v) => onFilter({ ...filter, level: v === "all" ? "all" : Number(v) })} />
      <Select label={tb("loc.ui.bag.filter.bound")} value={filter.bound ?? "all"} options={bound} onChange={(v) => onFilter({ ...filter, bound: v as NonNullable<BagFilter["bound"]> })} />
      <Checkbox label={tb("loc.ui.bag.filter.wearable")} checked={filter.wearableOnly === true} onChange={(next) => onFilter({ ...filter, wearableOnly: next })} />
    </div>
  );
}

/** 筛选为空时写出的当前筛选：品类、名称，再加上设了的品阶、阶数、绑定。 */
export function filterSummary(f: BagFilter): string {
  const category = tb(`loc.ui.bag.category.${f.category}`);
  const text = f.search.trim();
  const parts = [text === "" ? category : tb("loc.ui.bag.filter_search", { category, text })];
  if (f.quality !== undefined && f.quality !== "all") parts.push(t(`loc.ui.quality.${f.quality}`));
  if (f.tier !== undefined && f.tier !== "all") parts.push(tb("loc.ui.bag.filter.tier_n", { tier: f.tier }));
  if (f.level !== undefined && f.level !== "all") parts.push(realmNodeLabel(f.level));
  if (f.bound !== undefined && f.bound !== "all") parts.push(tb(`loc.ui.bag.filter.bound.${f.bound}`));
  if (f.wearableOnly === true) parts.push(tb("loc.ui.bag.filter.wearable"));
  return parts.join(tb("loc.ui.bag.filter.sep"));
}
