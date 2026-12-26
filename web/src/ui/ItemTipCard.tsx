// 物品提示卡片（装备详情加对比、堆叠详情）：背包、角色、仓库、商店直接用；HUD 快捷栏经 LazyItemHoverTip 懒加载它（HUD 分包减重）。
import type { ReactElement } from "react";
import { ComparePanel, type ComparePanelProps, type CompareRow } from "./ComparePanel";
import { ItemTooltip, type ItemDetailView } from "./ItemTooltip";
import { StackTooltip, type StackDetailView } from "./StackTooltip";
import "./item-tooltip.css";

/**
 * 一件物品的提示内容（全部是服务端视图换成的显示数据）：装备给详情与可选的对比行（候选减已穿戴，逐项取自两件的 display_stats），
 * 堆叠给堆叠详情。背包、角色、仓库、商店、快捷栏都用这一份。
 */
export type ItemTip =
  | {
      readonly kind: "equipment";
      readonly detail: ItemDetailView;
      readonly compare?: readonly CompareRow[] | undefined;
      /** 服务端对比回复换成的面板状态（P2-C04）；给了就用它，不再用 compare。 */
      readonly compareView?: ComparePanelProps | undefined;
    }
  | { readonly kind: "stack"; readonly detail: StackDetailView };

/** 对比面板的结论：服务端没有给推荐，只列差值；各项都为 0 时写“两件属性相同”。 */
const compareRecommendation = (rows: readonly CompareRow[]): "equal" | "none" => (rows.length > 0 && rows.every((r) => r.delta === 0) ? "equal" : "none");

/** 提示卡片：装备详情（加对比）或堆叠详情。也用于背包选中详情区、角色窗口详情栏。 */
export function ItemTipCard({ tip }: { readonly tip: ItemTip }): ReactElement {
  if (tip.kind === "stack") return <StackTooltip view="ready" stack={tip.detail} />;
  return (
    <div className="ui-item-card">
      <ItemTooltip view="ready" item={tip.detail} />
      {tip.compareView !== undefined ? <ComparePanel {...tip.compareView} /> : tip.compare === undefined ? null : <ComparePanel view="ready" rows={tip.compare} recommendation={compareRecommendation(tip.compare)} />}
    </div>
  );
}

