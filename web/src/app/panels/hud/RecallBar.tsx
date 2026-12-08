// 回城读条（P2-C10，UI-HUD-007 的回城部分；02_requirements/09 §7）：撤离部分在 P4。
// 只显示服务端给的状态与绝对时间戳：读条进度 =（现在 − 开始）/（结束 − 开始），冷却剩余按到期时刻算，
// 读条时长、冷却时长都不写死；重连中显示“正在确认”，重连后显示服务端给的确定结果。
import { useEffect, useState, type ReactElement } from "react";
import { th } from "../../../i18n/hud";
import { cssNumbers } from "../../../ui/css-vars";
import config from "./hud-config.json";
import type { HudRecall, RecallInterrupt } from "./hud-types";
import "./recall.css";

export interface RecallBarProps {
  readonly recall: HudRecall;
  readonly now: () => number;
}

const MS_PER_S = 1000;
const PERCENT = 100;

const leftSeconds = (endsAtMs: number, nowMs: number): number => Math.max(0, Math.ceil((endsAtMs - nowMs) / MS_PER_S));

/** 读条进度（0–100 的整数）。 */
export function recallPercent(startedAtMs: number, endsAtMs: number, nowMs: number): number {
  const span = endsAtMs - startedAtMs;
  if (span <= 0) return PERCENT;
  return Math.round(Math.min(1, Math.max(0, (nowMs - startedAtMs) / span)) * PERCENT);
}

/** 有时间在走（读条、冷却）时按 HUD 轮询间隔刷新。 */
function useTicking(recall: HudRecall, now: () => number): number {
  const [nowMs, setNowMs] = useState(now);
  const moving = recall.state === "channeling" || recall.state === "cooldown" || recall.state === "interrupted";
  useEffect(() => {
    setNowMs(now());
    if (!moving) return undefined;
    const id = setInterval(() => setNowMs(now()), config.pollMs);
    return () => clearInterval(id);
  }, [recall, now, moving]);
  return nowMs;
}

function Channeling({ startedAtMs, endsAtMs, nowMs }: { readonly startedAtMs: number; readonly endsAtMs: number; readonly nowMs: number }): ReactElement {
  const percent = recallPercent(startedAtMs, endsAtMs, nowMs);
  const seconds = (Math.max(0, endsAtMs - nowMs) / MS_PER_S).toFixed(1);
  return (
    <div className="hud-recall__track" role="progressbar" aria-label={th("loc.ui.hud.recall.label")} aria-valuemin={0} aria-valuemax={PERCENT} aria-valuenow={percent} style={cssNumbers({ "--recall-pct": percent })}>
      <span className="hud-recall__fill" />
      <span className="hud-recall__text">{th("loc.ui.hud.recall.channeling", { seconds })}</span>
    </div>
  );
}

/** 自己取消（Esc、再按回城键、走动）写“已取消”，其余写“被打断”（ISS-274②）。 */
function interruptText(reason: RecallInterrupt): string {
  if (reason === "cancel") return th("loc.ui.hud.recall.cancelled");
  if (reason === "move") return th("loc.ui.hud.recall.cancelled_by", { reason: th("loc.ui.hud.recall.reason.move") });
  return th("loc.ui.hud.recall.interrupted", { reason: th(`loc.ui.hud.recall.reason.${reason}`) });
}

function textOf(recall: HudRecall, nowMs: number): string {
  switch (recall.state) {
    case "querying":
      return th("loc.ui.hud.recall.querying");
    case "arrived":
      return th(recall.resumed ? "loc.ui.hud.recall.arrived_resumed" : "loc.ui.hud.recall.arrived");
    case "interrupted": {
      const head = (recall.resumed ? th("loc.ui.hud.recall.resumed") : "") + interruptText(recall.reason);
      const left = leftSeconds(recall.cooldownEndsAtMs, nowMs);
      return left > 0 ? th("loc.ui.hud.recall.with_cooldown", { head, cooldown: th("loc.ui.hud.recall.cooldown", { seconds: left }) }) : head;
    }
    case "cooldown":
      return th("loc.ui.hud.recall.cooldown", { seconds: leftSeconds(recall.cooldownEndsAtMs, nowMs) });
    case "channeling":
      return "";
  }
}

export function RecallBar({ recall, now }: RecallBarProps): ReactElement | null {
  const nowMs = useTicking(recall, now);
  if (recall.state === "cooldown" && leftSeconds(recall.cooldownEndsAtMs, nowMs) === 0) return null;
  return (
    <div className="hud-recall" data-testid="hud-recall" data-state={recall.state} role="status" aria-live="polite">
      {recall.state === "channeling" ? <Channeling startedAtMs={recall.startedAtMs} endsAtMs={recall.endsAtMs} nowMs={nowMs} /> : <span className="hud-recall__text">{textOf(recall, nowMs)}</span>}
    </div>
  );
}
