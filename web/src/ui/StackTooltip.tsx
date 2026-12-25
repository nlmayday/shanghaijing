import type { ReactElement, ReactNode } from "react";
import type { ResourceId } from "../assets/manifest";
import { t } from "../i18n";
import { TipIcon } from "./TipIcon";
import { ti } from "../i18n/item-tip";
import { cssVars } from "./css-vars";
import { effectText, msSecondsText, sellText, type StackSell, type StackUseEffect } from "./item-format";
import { StateView } from "./StateView";
import type { QualityId, ViewState } from "./types";
import "./item-tooltip.css";

/**
 * 堆叠物品（材料、药品、任务物品）的提示视图：全部取自服务端 StackView，文字已解析好。
 * 可选项（堆叠上限、出售、说明、使用效果、冷却时长）是后端将补的字段（StackView 19–24），没给就不画那一行，不写占位数。
 */
export interface StackDetailView {
  readonly name: string;
  /** 物品图标（模板的 icon_asset_id）；没有不画。 */
  readonly iconId?: ResourceId | undefined;
  /** null：模板没有品阶，不写品阶。 */
  readonly quality: QualityId | null;
  readonly categoryText?: string | undefined;
  /** 数量；商店商品这类还没有数量的不给。 */
  readonly amount?: number | undefined;
  readonly bound: boolean;
  readonly cooldownGroupText?: string | undefined;
  readonly stackMax?: number | undefined;
  readonly sell?: StackSell | undefined;
  readonly descriptionText?: string | undefined;
  readonly useEffect?: StackUseEffect | undefined;
  /** 冷却时长（毫秒，配置原值）；0 或不给为没有。 */
  readonly cooldownMs?: number | undefined;
}

export type StackTooltipProps =
  | Exclude<ViewState, { readonly view: "ready" }>
  | { readonly view: "ready"; readonly stack: StackDetailView };

function Line({ row, label, children }: { readonly row: string; readonly label: string; readonly children: ReactNode }): ReactElement {
  return (
    <div className="ui-item-tip__line" data-row={row}>
      <dt className="ui-item-tip__key">{label}</dt>
      <dd className="ui-item-tip__val">{children}</dd>
    </div>
  );
}

function Header({ stack }: { readonly stack: StackDetailView }): ReactElement {
  return (
    <header className="ui-item-tip__head">
      <TipIcon id={stack.iconId} label={stack.name} />
      <span className="ui-item-tip__name">{stack.name}</span>
      {stack.quality === null ? null : (
        <span className="ui-item-tip__quality">
          <span className="ui-item-tip__mark" style={cssVars({ "--mark-shape": `var(--q-${stack.quality}-mark)` })} aria-hidden="true" />
          <span>{t(`loc.ui.quality.${stack.quality}`)}</span>
        </span>
      )}
    </header>
  );
}

function Rows({ stack }: { readonly stack: StackDetailView }): ReactElement {
  const effect = stack.useEffect === undefined ? null : effectText(stack.useEffect);
  return (
    <dl className="ui-item-tip__list">
      {stack.categoryText === undefined ? null : <Line row="category" label={ti("loc.ui.item_tip.row.category")}>{stack.categoryText}</Line>}
      {stack.amount === undefined ? null : <Line row="amount" label={ti("loc.ui.item_tip.row.amount")}>{stack.amount}</Line>}
      {stack.stackMax === undefined ? null : <Line row="stack_max" label={ti("loc.ui.item_tip.row.stack_max")}>{stack.stackMax}</Line>}
      {effect === null ? null : <Line row="effect" label={ti("loc.ui.item_tip.row.effect")}>{effect}</Line>}
      {stack.cooldownMs === undefined || stack.cooldownMs <= 0 ? null : <Line row="cooldown" label={ti("loc.ui.item_tip.row.cooldown")}>{msSecondsText(stack.cooldownMs)}</Line>}
      {stack.cooldownGroupText === undefined ? null : <Line row="cooldown_group" label={ti("loc.ui.item_tip.row.cooldown_group")}>{stack.cooldownGroupText}</Line>}
      {stack.sell === undefined ? null : <Line row="sell" label={ti("loc.ui.item_tip.row.sell")}>{sellText(stack.sell)}</Line>}
    </dl>
  );
}

// 堆叠提示（P2-C02 接线）：与装备提示同一套外观与五种状态。
export function StackTooltip(props: StackTooltipProps): ReactElement {
  if (props.view !== "ready") {
    return (
      <div className="ui-item-tip" data-state={props.view}>
        <StateView state={props.view === "empty" ? { ...props, emptyText: props.emptyText || t("loc.ui.item_tip.empty") } : props} />
      </div>
    );
  }
  const { stack } = props;
  const style = stack.quality === null ? undefined : cssVars({ "--tip-q": `var(--q-${stack.quality})`, "--tip-q-border": `var(--q-${stack.quality}-border)` });
  return (
    <div className="ui-item-tip" role="group" aria-label={stack.name} data-state="ready" data-quality={stack.quality ?? undefined} style={style}>
      <Header stack={stack} />
      <Rows stack={stack} />
      {stack.descriptionText === undefined ? null : (
        <p className="ui-item-tip__desc" data-row="desc">
          {stack.descriptionText}
        </p>
      )}
      <p className="ui-item-tip__bound" data-bound={stack.bound}>
        {stack.bound ? t("loc.ui.item_tip.bound") : t("loc.ui.item_tip.unbound")}
      </p>
    </div>
  );
}
