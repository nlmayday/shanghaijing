import type { ReactElement } from "react";
import { th } from "../../../i18n/hud";
import type { HudExp, HudPhase } from "./hud-types";
import { Tooltip } from "../../../ui";

export interface ExpBarProps {
  readonly phase: HudPhase;
  /** 服务端下发的修为与突破所需；没有数据为 null（显示“—”）。 */
  readonly exp: HudExp | null;
}

/** 万分比：百分比保留两位小数。门槛高的节点打一只怪只涨零点零几，一位小数会看不出在涨（2026-12-15 总指挥意见）。 */
const BASIS = 10_000;
const PER_PERCENT = 100;
const DECIMALS = 2;

/** 百分比文字：万分比向下取整再显示两位小数（只是把服务端两个整数换成显示文字）。 */
function percentText(exp: HudExp): string {
  const basis =
    exp.required > 0
      ? Math.min(BASIS, Math.floor((exp.current * BASIS) / exp.required))
      : BASIS;
  return (basis / PER_PERCENT).toFixed(DECIMALS);
}

/** 悬停提示：读取中、出错用说明；修为已满（服务端 cultivation_full）写需突破；其余有数据时写“修为 当前/门槛”。 */
function titleText(
  phase: HudPhase,
  exp: HudExp | null,
  full: boolean,
): string | undefined {
  if (phase === "loading") return th("loc.ui.hud.exp.loading");
  if (phase === "error") return th("loc.ui.hud.exp.error");
  if (full) return th("loc.ui.hud.exp.full_hint");
  return exp === null
    ? undefined
    : th("loc.ui.hud.exp.detail", {
        current: exp.current,
        required: exp.required,
      });
}

function valueText(phase: HudPhase, exp: HudExp | null): string {
  if (exp === null || phase !== "ready") return th("loc.ui.hud.exp.none");
  if (exp.full === true) return th("loc.ui.hud.exp.full");
  return th("loc.ui.hud.exp.percent", { value: percentText(exp) });
}

// 底部横贯全宽的经验条（DEC-2026-167）：细条，右端百分比。经验即当前境界节点的修为进度。
// 节点内修为已满（服务端 cultivation_full，P2-B09c）时右端一直写“已满”，悬停提示需突破。
export function ExpBar({ phase, exp }: ExpBarProps): ReactElement {
  const ratio =
    exp !== null && exp.required > 0 && phase === "ready"
      ? Math.min(1, exp.current / exp.required)
      : 0;
  const full = exp !== null && phase === "ready" && exp.full === true;
  const hint = titleText(phase, exp, full);
  // 悬停提示用游戏内提示框（ui/Tooltip），不用浏览器原生 title（样式不统一，截图也拍不到）。
  const bar = (
    <div
      className="hud-exp"
      data-testid="hud-exp"
      data-phase={phase}
      data-empty={exp === null}
      data-full={full}
      role="progressbar"
      aria-label={th("loc.ui.hud.exp.label")}
      aria-valuemin={0}
      aria-valuemax={exp?.required ?? 0}
      aria-valuenow={exp?.current ?? 0}
    >
      <span className="hud-exp__label" aria-hidden="true">
        {th("loc.ui.hud.exp.label")}
      </span>
      <span
        className="hud-exp__track"
        data-testid="hud-exp-track"
        key={exp?.nodeUpTick ?? "none"}
        data-flash={exp?.nodeUpTick === undefined ? undefined : "true"}
      >
        <span className="hud-exp__fill" style={{ width: `${ratio * 100}%` }} />
      </span>
      <span className="hud-exp__value" data-testid="hud-exp-value">
        {valueText(phase, exp)}
      </span>
    </div>
  );
  return hint === undefined ? (
    bar
  ) : (
    <Tooltip block content={hint}>
      {bar}
    </Tooltip>
  );
}
