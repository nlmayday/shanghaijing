import type { ReactElement } from "react";
import { th } from "../../../i18n/hud";
import type { HudDanger } from "./hud-types";

const MS_PER_TENTH = 100;
const TENTHS_PER_S = 10;

/** 剩余秒数，一位小数，向上取（提示宁可早不可晚）。 */
const secondsOf = (ms: number): string => (Math.ceil(ms / MS_PER_TENTH) / TENTHS_PER_S).toFixed(1);

// UI-HUD-005 关键提示：自己站在敌方预警里或被敌方单体技能锁定时，在屏幕中央偏上写“躲开”与倒计时。
// 图标形状＋文字＋颜色三样一起，不只靠颜色（04_ux/02 §10）；危险预警不能关闭，所以这里不受 HUD 元素开关控制。
export function DangerPrompt({ danger, inline = false }: { readonly danger: HudDanger; readonly inline?: boolean }): ReactElement {
  return (
    <div className={`hud-danger${inline ? " hud-danger--inline" : ""}`} data-testid="hud-danger" data-kind={danger.kind} {...(danger.leaving === true ? { "data-leaving": "true" } : {})} role="alert">
      <svg className="hud-danger__icon" viewBox="0 0 24 24" aria-hidden="true">
        {danger.kind === "area" ? <path d="M12 2 23 21H1Z M11 9h2v6h-2Z M11 17h2v2h-2Z" fillRule="evenodd" /> : <path d="M12 2a10 10 0 1 0 0 20 10 10 0 0 0 0-20Zm0 4a6 6 0 1 1 0 12 6 6 0 0 1 0-12Zm0 4a2 2 0 1 0 0 4 2 2 0 0 0 0-4Z" fillRule="evenodd" />}
      </svg>
      <span className="hud-danger__text">{th(danger.kind === "area" ? "loc.ui.hud.danger.area" : "loc.ui.hud.danger.targeted")}</span>
      <span className="hud-danger__time">{th("loc.ui.hud.danger.seconds", { s: secondsOf(danger.remainingMs) })}</span>
    </div>
  );
}
