import type { ReactElement, ReactNode } from "react";
import type { ResourceId } from "../assets/manifest";
import { t } from "../i18n";
import { TipIcon } from "./TipIcon";
import { cssVars } from "./css-vars";
import { StateView } from "./StateView";
import type { QualityId, ViewState } from "./types";
import "./item-tooltip.css";

export interface ItemStatRow {
  readonly label: string;
  readonly value: string;
}

export interface ItemAffixRow {
  readonly label: string;
  /** 这条词条加的数值（“+0.8%”）；服务端读不懂的词条不给。 */
  readonly value?: string | undefined;
  readonly tierText: string;
}

/**
 * 物品详情视图：全部由服务端下发、文字已解析好（AGENTS.md §4：客户端不算数值）。
 * 品阶给 ID，界面同时显示颜色、纹样与文字（04_ux/02 §10）。
 */
export interface ItemDetailView {
  readonly name: string;
  /** 物品图标（模板的 icon_asset_id）；没有不画。 */
  readonly iconId?: ResourceId | undefined;
  readonly quality: QualityId;
  readonly aptitudeText?: string | undefined;
  readonly baseStats: readonly ItemStatRow[];
  readonly affixes: readonly ItemAffixRow[];
  readonly sourceText: string;
  readonly bound: boolean;
  readonly classText?: string | undefined;
  readonly realmText?: string | undefined;
}

export type ItemTooltipProps =
  | Exclude<ViewState, { readonly view: "ready" }>
  | { readonly view: "ready"; readonly item: ItemDetailView };

function Line({ label, children }: { readonly label: string; readonly children: ReactNode }): ReactElement {
  return (
    <div className="ui-item-tip__line">
      <dt className="ui-item-tip__key">{label}</dt>
      <dd className="ui-item-tip__val">{children}</dd>
    </div>
  );
}

function Header({ item }: { readonly item: ItemDetailView }): ReactElement {
  return (
    <header className="ui-item-tip__head">
      <TipIcon id={item.iconId} label={item.name} />
      <span className="ui-item-tip__name">{item.name}</span>
      <span className="ui-item-tip__quality">
        <span className="ui-item-tip__mark" style={cssVars({ "--mark-shape": `var(--q-${item.quality}-mark)` })} aria-hidden="true" />
        <span>{t(`loc.ui.quality.${item.quality}`)}</span>
      </span>
    </header>
  );
}

function Stats({ item }: { readonly item: ItemDetailView }): ReactElement {
  return (
    <>
      {item.baseStats.length === 0 ? null : (
        <>
          <h3 className="ui-item-tip__section">{t("loc.ui.item_tip.base")}</h3>
          <dl className="ui-item-tip__list">
            {item.baseStats.map((s) => (
              <Line key={s.label} label={s.label}>
                {s.value}
              </Line>
            ))}
          </dl>
        </>
      )}
      <h3 className="ui-item-tip__section">{t("loc.ui.item_tip.affixes")}</h3>
      {item.affixes.length === 0 ? (
        <p className="ui-item-tip__none">{t("loc.ui.item_tip.no_affix")}</p>
      ) : (
        <ul className="ui-item-tip__affixes">
          {item.affixes.map((a) => (
            <li key={`${a.label}${a.value ?? ""}${a.tierText}`} className="ui-item-tip__affix">
              <span>{a.label}</span>
              {a.value === undefined ? null : <span className="ui-item-tip__affix-value">{a.value}</span>}
              <span className="ui-item-tip__tier">{a.tierText}</span>
            </li>
          ))}
        </ul>
      )}
    </>
  );
}

function Requirements({ item }: { readonly item: ItemDetailView }): ReactElement {
  return (
    <dl className="ui-item-tip__list">
      {item.aptitudeText !== undefined ? <Line label={t("loc.ui.item_tip.aptitude")}>{item.aptitudeText}</Line> : null}
      {item.classText !== undefined ? <Line label={t("loc.ui.item_tip.class")}>{item.classText}</Line> : null}
      {item.realmText !== undefined ? <Line label={t("loc.ui.item_tip.realm")}>{item.realmText}</Line> : null}
      <Line label={t("loc.ui.item_tip.source")}>{item.sourceText}</Line>
    </dl>
  );
}

// 物品提示（P2-C02）：名称、品阶、资质、基础属性、词条与档位、门派与境界、来源、绑定状态。长名称换行，不出框。
export function ItemTooltip(props: ItemTooltipProps): ReactElement {
  if (props.view !== "ready") {
    return (
      <div className="ui-item-tip" data-state={props.view}>
        <StateView state={props.view === "empty" ? { ...props, emptyText: props.emptyText || t("loc.ui.item_tip.empty") } : props} />
      </div>
    );
  }
  const { item } = props;
  const style = cssVars({ "--tip-q": `var(--q-${item.quality})`, "--tip-q-border": `var(--q-${item.quality}-border)` });
  return (
    <div className="ui-item-tip" role="group" aria-label={item.name} data-state="ready" data-quality={item.quality} style={style}>
      <Header item={item} />
      <Requirements item={item} />
      <Stats item={item} />
      <p className="ui-item-tip__bound" data-bound={item.bound}>
        {item.bound ? t("loc.ui.item_tip.bound") : t("loc.ui.item_tip.unbound")}
      </p>
    </div>
  );
}
