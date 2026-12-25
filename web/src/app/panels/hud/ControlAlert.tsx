import type { ReactElement } from "react";
import { hasCopy, lookupCopy } from "../../../i18n";
import { th } from "../../../i18n/hud";
import { statusIconId } from "./hud-model";
import { StatusGlyph } from "./status-glyph";
import type { HudControl, HudIconRenderer } from "./hud-types";

const MS_PER_TENTH = 100;
const TENTHS_PER_S = 10;

/** 剩余秒数，一位小数，向上取。 */
const secondsOf = (ms: number): string => (Math.ceil(ms / MS_PER_TENTH) / TENTHS_PER_S).toFixed(1);

const nameOf = (statusId: string): string => {
  const key = `loc.status.${statusId}.name`;
  return hasCopy(key) ? lookupCopy(key) : statusId;
};

// 失控提示（P2-A02 接线；04_ux/02 UI-HUD-003 技能区“被控、沉默”、UI-HUD-005 关键提示）：被眩晕、沉默、缴械、定身、
// 击退时，在角色与技能栏之间写状态名、做不了什么和剩余秒数。能不能行动由服务端判定，这里只把服务端给的状态显示出来。
export function ControlAlert({ control, icon, inline = false }: { readonly control: HudControl; readonly icon: HudIconRenderer; readonly inline?: boolean }): ReactElement {
  const name = nameOf(control.statusId);
  return (
    <div className={`hud-control${inline ? " hud-control--inline" : ""}`} data-testid="hud-control" data-kind={control.kind} role="status">
      <span className="hud-control__icon">
        {icon(statusIconId(control.statusId), name)}
        <StatusGlyph name={name} />
      </span>
      <span className="hud-control__name">{name}</span>
      <span className="hud-control__effect">{th(`loc.ui.hud.control.${control.kind}`)}</span>
      {control.remainingMs === null ? null : <span className="hud-control__time">{th("loc.ui.hud.danger.seconds", { s: secondsOf(control.remainingMs) })}</span>}
    </div>
  );
}
