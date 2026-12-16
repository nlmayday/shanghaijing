// 物品提示的显示格式（P2-C02）：只换单位（万分比→百分数、毫秒→秒），整数拆分，不做浮点运算，不算任何总量。
import { ti } from "../i18n/item-tip";

const BPS_PER_PERCENT = 100;
const MS_PER_S = 1000;

/** 整数 value ÷ scale 写成十进制：整数部分与小数部分分开取，去掉小数末尾的 0。 */
function decimal(value: number, scale: number, digits: number): string {
  const abs = Math.abs(Math.trunc(value));
  const whole = Math.floor(abs / scale);
  const frac = String(abs % scale).padStart(digits, "0").replace(/0+$/u, "");
  return `${value < 0 ? "-" : ""}${whole}${frac === "" ? "" : `.${frac}`}`;
}

/** 万分比的百分数（不带 %）：300 → "3"，425 → "4.25"。 */
export const bpsNumber = (bps: number): string => decimal(bps, BPS_PER_PERCENT, 2);

/** 万分比写成百分数：300 → "3%"。 */
export const bpsPercentText = (bps: number): string => `${bpsNumber(bps)}%`;

/** 毫秒的秒数（不带单位）：1500 → "1.5"。 */
export const msSeconds = (ms: number): string => decimal(ms, MS_PER_S, 3);

/** 毫秒写成“N 秒”。 */
export const msSecondsText = (ms: number): string => ti("loc.ui.item_tip.seconds", { s: msSeconds(ms) });

/** 出售：服务端给的单价（灵石），或不可出售。 */
export type StackSell = { readonly kind: "price"; readonly amount: bigint } | { readonly kind: "not_sellable" };

export const sellText = (sell: StackSell): string => (sell.kind === "price" ? ti("loc.ui.item_tip.sell_price", { amount: sell.amount }) : ti("loc.ui.item_tip.not_sellable"));

/**
 * 消耗品使用效果（StackView.use_effect，后端将补）：文字已解析，数值是配置原值。
 * amountBpsPerTick 是每跳恢复的资源上限万分比；客户端只换单位，不算总量。
 */
export interface StackUseEffect {
  /** summary_key 的文案（有就整句显示）。 */
  readonly summaryText?: string | undefined;
  /** 资源名（hp → 生命、mp → 灵力）。 */
  readonly resourceText?: string | undefined;
  readonly amountBpsPerTick?: number | undefined;
  /** 每跳固定回复量（配置原值）。 */
  readonly amountFlat?: number | undefined;
  readonly durationMs?: number | undefined;
  readonly tickMs?: number | undefined;
}

/** 效果一句话：“每 1 秒恢复最大生命 3%，持续 5 秒”；字段不全时用 summary 文案，都没有为 null（不画这一行）。 */
export function effectText(e: StackUseEffect): string | null {
  const { resourceText, amountBpsPerTick, amountFlat, tickMs, durationMs } = e;
  if (resourceText !== undefined && tickMs !== undefined && durationMs !== undefined) {
    if (amountBpsPerTick !== undefined) return ti("loc.ui.item_tip.effect_text", { tick: msSeconds(tickMs), resource: resourceText, pct: bpsNumber(amountBpsPerTick), duration: msSeconds(durationMs) });
    if (amountFlat !== undefined) return ti("loc.ui.item_tip.effect_text_flat", { tick: msSeconds(tickMs), resource: resourceText, amount: amountFlat, duration: msSeconds(durationMs) });
  }
  return e.summaryText ?? null;
}
