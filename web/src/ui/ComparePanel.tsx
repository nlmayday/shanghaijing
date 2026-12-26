import type { ReactElement } from "react";
import { t } from "../i18n";
import { StateView } from "./StateView";
import type { ViewState } from "./types";
import "./compare.css";

/** 一项差值：由服务端算好（候选减已穿戴）；flat 为整数，bps 为万分点。客户端只负责显示。 */
export interface CompareRow {
  /** 服务端属性 ID（服务端对比回复给的行才有）；画成 data-stat，e2e 按它对照穿戴后的属性变化。 */
  readonly statId?: string;
  readonly label: string;
  readonly delta: number;
  readonly unit: "flat" | "bps";
}

/** 推荐只有三种（04_ux/02 §5.2），由服务端判定。 */
export type CompareRecommendation = "clear" | "situational" | "unknown";

/** 面板入参：none 表示不显示推荐行（服务端结论为“更差”时，只列差值）；equal 表示两件属性相同（写一句，不列推荐）。 */
export type CompareRecommendationProp = CompareRecommendation | "none" | "equal";

export type ComparePanelProps =
  | Exclude<ViewState, { readonly view: "ready" }>
  | { readonly view: "ready"; readonly rows: readonly CompareRow[]; readonly recommendation: CompareRecommendationProp };

type Sign = "up" | "down" | "same";

const MINUS = "−";
const BPS_PER_PERCENT = 100;
const numberFormat = new Intl.NumberFormat("zh-CN");

function signOf(delta: number): Sign {
  if (delta > 0) return "up";
  if (delta < 0) return "down";
  return "same";
}

// 万分点按整数拆成整数部分与两位小数，去掉末尾的 0；不做浮点运算。
function formatBps(abs: number): string {
  const whole = Math.floor(abs / BPS_PER_PERCENT);
  const frac = String(abs % BPS_PER_PERCENT).padStart(2, "0").replace(/0+$/u, "");
  return `${numberFormat.format(whole)}${frac === "" ? "" : `.${frac}`}%`;
}

export function formatDelta(row: CompareRow): string {
  const abs = Math.abs(row.delta);
  const body = row.unit === "bps" ? formatBps(abs) : numberFormat.format(abs);
  const sign = signOf(row.delta);
  return sign === "up" ? `+${body}` : sign === "down" ? `${MINUS}${body}` : body;
}

function Row({ row }: { readonly row: CompareRow }): ReactElement {
  const sign = signOf(row.delta);
  return (
    <li className="ui-compare__row" data-sign={sign} data-stat={row.statId} data-delta={row.statId === undefined ? undefined : row.delta}>
      <span className="ui-compare__label">{row.label}</span>
      <span className="ui-compare__delta">{formatDelta(row)}</span>
      <span className="ui-compare__sign">
        <span className="ui-compare__mark" aria-hidden="true" />
        {t(`loc.ui.compare.sign.${sign}`)}
      </span>
    </li>
  );
}

// 对比面板（P2-C02）：只列服务端给的逐项差值；正负用符号与文字区分，颜色只作辅助；不画单独的绿箭头。
export function ComparePanel(props: ComparePanelProps): ReactElement {
  const equal = props.view === "ready" && props.recommendation === "equal";
  const ready = props.view === "ready" && props.rows.length > 0 && !equal ? props : null;
  const emptyText = equal ? t("loc.ui.compare.equal") : t("loc.ui.compare.no_diff");
  const state: ViewState = props.view === "ready" ? (ready ? { view: "ready" } : { view: "empty", emptyText }) : props;
  return (
    <section className="ui-compare" data-state={state.view} aria-label={t("loc.ui.compare.title")}>
      <h3 className="ui-compare__title">{t("loc.ui.compare.title")}</h3>
      <StateView state={state}>
        {ready ? (
          <>
            <ul className="ui-compare__rows">
              {ready.rows.map((row) => (
                <Row key={row.label} row={row} />
              ))}
            </ul>
            {ready.recommendation === "none" || ready.recommendation === "equal" ? null : (
              <p className="ui-compare__rec" data-recommendation={ready.recommendation}>
                <span className="ui-compare__rec-key">{t("loc.ui.compare.recommend")}</span>
                <span className="ui-compare__rec-val">{t(`loc.ui.compare.rec.${ready.recommendation}`)}</span>
              </p>
            )}
          </>
        ) : null}
      </StateView>
    </section>
  );
}
