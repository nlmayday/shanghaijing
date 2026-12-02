import { t } from "../../../i18n";

const pad = (n: number): string => String(n).padStart(2, "0");

/** 最近登录：本地时间 YYYY-MM-DD HH:mm；从未进入过显示“尚未进入”。 */
export function formatLogin(ms: number): string {
  if (ms <= 0) return t("loc.ui.role.never_entered");
  const d = new Date(ms);
  return `${d.getFullYear()}-${pad(d.getMonth() + 1)}-${pad(d.getDate())} ${pad(d.getHours())}:${pad(d.getMinutes())}`;
}
