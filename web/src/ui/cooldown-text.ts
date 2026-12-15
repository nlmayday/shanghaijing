import { t } from "../i18n";

const MS_PER_TENTH = 100;
const TENTHS_PER_S = 10;

/** 冷却中使用物品时的提示：“冷却中，还剩 2.3 秒”（向上取到 0.1 秒；剩余时间来自服务端到期时刻）。 */
export function cooldownLeftText(leftMs: number): string {
  const seconds = (Math.ceil(leftMs / MS_PER_TENTH) / TENTHS_PER_S).toFixed(1);
  return t("loc.ui.item.cooldown", { seconds });
}
