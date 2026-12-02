import type { ReactElement } from "react";
import { th } from "../../../i18n/hud";
import type { HudExp, HudPhase } from "./hud-types";

export interface ExpBarProps {
  readonly phase: HudPhase;
  /** 服务端下发的修为与突破所需；没有数据为 null（显示“—”）。 */
  readonly exp: HudExp | null;
}

const PERMILLE = 1000;
const TENTHS = 10;

/** 百分比文字：千分比向下取整再显示一位小数（只是把服务端两个整数换成显示文字）。 */
function percentText(exp: HudExp): string {
  const permille = exp.required > 0 ? Math.min(PERMILLE, Math.floor((exp.current * PERMILLE) / exp.required)) : PERMILLE;
  return (permille / TENTHS).toFixed(1);
}

function valueText(phase: HudPhase, exp: HudExp | null): string {
  if (exp === null || phase !== "ready") return th("loc.ui.hud.exp.none");
  return th("loc.ui.hud.exp.percent", { value: percentText(exp) });
}

// 底部横贯全宽的经验条（DEC-2026-167）：细条，右端百分比。经验即当前境界节点的修为进度。
export function ExpBar({ phase, exp }: ExpBarProps): ReactElement {
  const ratio = exp !== null && exp.required > 0 && phase === "ready" ? Math.min(1, exp.current / exp.required) : 0;
  const note = phase === "loading" ? th("loc.ui.hud.exp.loading") : phase === "error" ? th("loc.ui.hud.exp.error") : undefined;
  return (
    <div
      className="hud-exp"
      data-testid="hud-exp"
      data-phase={phase}
      data-empty={exp === null}
      role="progressbar"
      aria-label={th("loc.ui.hud.exp.label")}
      aria-valuemin={0}
      aria-valuemax={exp?.required ?? 0}
      aria-valuenow={exp?.current ?? 0}
      title={note}
    >
      <span className="hud-exp__label" aria-hidden="true">
        {th("loc.ui.hud.exp.label")}
      </span>
      <span className="hud-exp__track">
        <span className="hud-exp__fill" style={{ width: `${ratio * 100}%` }} />
      </span>
      <span className="hud-exp__value" data-testid="hud-exp-value">
        {valueText(phase, exp)}
      </span>
    </div>
  );
}
