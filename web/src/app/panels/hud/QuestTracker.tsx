// HUD 任务追踪（P2-C08；04_ux/02 §5.1 左侧中部；02_requirements/14 §3、§14）。
// 总指挥裁决：可追踪 8 条（02_requirements/14 §3），默认展开 3 条，其余收成一行，点开在本格内滚动展开。
// 只显示与报告意图：点条目报告 onNavigate，寻路与 navigation.route.result 由世界层做；寻路连续失败时世界层给 navigationFailed，这里停下并提示。
// 标题与目标是服务端下发的文案键，经 resolve 取（默认查主表），缺键显示键名并上报。
import { useState, type ReactElement } from "react";
import { lookupCopy } from "../../../i18n";
import { th } from "../../../i18n/hud";
import config from "./hud-config.json";
import type { HudQuestTrack, HudQuestTracker } from "./quest-tracker-types";
import "./quest-tracker.css";

export interface QuestTrackerProps {
  readonly tracker: HudQuestTracker;
  /** 默认展开条数；默认读 hud-config.json（3 条），其余收成一行“另有 N 条”，点开后全部展开。 */
  readonly visible?: number;
  readonly resolve?: (key: string) => string;
  readonly onNavigate: (questId: string) => void;
  /** 打开任务日志（空态的按钮）；不给时空态只有说明。 */
  readonly onOpenLog?: () => void;
}

export function QuestTracker({ tracker, visible = config.questTrackerVisible, resolve = lookupCopy, onNavigate, onOpenLog }: QuestTrackerProps): ReactElement {
  return (
    <div className="hud-quest" data-testid="hud-quest-tracker" data-state={tracker.phase} role="group" aria-label={th("loc.ui.hud.quest.label")}>
      {tracker.phase === "ready" && tracker.entries.length === 0 ? (
        <EmptyBody onOpenLog={onOpenLog} />
      ) : (
        <TrackerBody tracker={tracker} visible={visible} resolve={resolve} onNavigate={onNavigate} />
      )}
    </div>
  );
}

function EmptyBody({ onOpenLog }: { readonly onOpenLog: (() => void) | undefined }): ReactElement {
  return (
    <>
      <p className="hud-quest__note">{th("loc.ui.hud.quest.empty")}</p>
      {onOpenLog === undefined ? null : (
        <button type="button" className="hud-quest__more" onClick={onOpenLog}>
          {th("loc.ui.hud.quest.open_log")}
        </button>
      )}
    </>
  );
}

function TrackerBody({ tracker, visible, resolve, onNavigate }: Required<Omit<QuestTrackerProps, "onOpenLog">>): ReactElement {
  const [expanded, setExpanded] = useState(false);
  if (tracker.phase === "loading") return <p className="hud-quest__note">{th("loc.ui.hud.quest.loading")}</p>;
  if (tracker.phase === "error") return <p className="hud-quest__note hud-quest__note--error">{th("loc.ui.hud.quest.error")}</p>;
  if (tracker.entries.length === 0) return <p className="hud-quest__note">{th("loc.ui.hud.quest.empty")}</p>;
  const folded = tracker.entries.length - visible;
  const shown = expanded ? tracker.entries : tracker.entries.slice(0, visible);
  const disabled = tracker.phase === "disabled";
  return (
    <>
      <ol className="hud-quest__list" data-expanded={expanded}>
        {shown.map((q) => (
          <li key={q.questId}>
            <Entry track={q} resolve={resolve} nav={navOf(tracker, q.questId)} disabled={disabled} onNavigate={onNavigate} />
          </li>
        ))}
      </ol>
      {folded > 0 ? (
        <button type="button" className="hud-quest__more" aria-expanded={expanded} onClick={() => setExpanded(!expanded)}>
          {expanded ? th("loc.ui.hud.quest.less") : th("loc.ui.hud.quest.more", { count: folded })}
        </button>
      ) : null}
      {tracker.phase === "disabled" ? <p className="hud-quest__note">{tracker.disabledReason}</p> : null}
      {tracker.navigationFailed && tracker.navigationCompleted === true ? (
        <p className="hud-quest__note" role="status">
          {th("loc.ui.hud.quest.nav_completed")}
        </p>
      ) : tracker.navigationFailed ? (
        <p className="hud-quest__note hud-quest__note--error" role="alert">
          {th("loc.ui.hud.quest.nav_failed")}
        </p>
      ) : null}
    </>
  );
}

type Nav = "none" | "navigating" | "stopped";

function navOf(tracker: HudQuestTracker, questId: string): Nav {
  if (tracker.navigatingId !== questId) return "none";
  return tracker.navigationFailed ? "stopped" : "navigating";
}

interface EntryProps {
  readonly track: HudQuestTrack;
  readonly resolve: (key: string) => string;
  readonly nav: Nav;
  readonly disabled: boolean;
  readonly onNavigate: (questId: string) => void;
}

function Entry({ track, resolve, nav, disabled, onNavigate }: EntryProps): ReactElement {
  // 前置目标查不到（空串）时只说“先完成前面的目标”（P2-B21）。
  const lockText = (key: string): string => (key === "" ? th("loc.ui.hud.quest.locked_plain") : th("loc.ui.hud.quest.locked", { name: resolve(key) }));
  const press = (): void => {
    if (!disabled) onNavigate(track.questId);
  };
  return (
    <button type="button" className="hud-quest__entry" data-testid="hud-quest-entry" data-nav={nav} data-locked={track.lockedByKey === undefined ? undefined : "true"} aria-disabled={disabled} onClick={press}>
      <span className="hud-quest__title">
        <span className="hud-quest__name">{resolve(track.titleKey)}</span>
        {nav === "navigating" ? <span className="hud-quest__tag">{th("loc.ui.hud.quest.navigating")}</span> : null}
        {nav === "stopped" ? <span className="hud-quest__tag hud-quest__tag--stop">{th("loc.ui.hud.quest.nav_stopped")}</span> : null}
      </span>
      <span className="hud-quest__goal">
        <span className="hud-quest__objective">{resolve(track.objectiveKey)}</span>
        {track.lockedByKey !== undefined ? (
          <span className="hud-quest__lock" data-testid="hud-quest-lock" title={lockText(track.lockedByKey)} aria-label={lockText(track.lockedByKey)} />
        ) : track.submittable ? (
          <span className="hud-quest__done">{th("loc.ui.hud.quest.submittable")}</span>
        ) : (
          <span className="hud-quest__progress">{th("loc.ui.hud.quest.progress", { current: track.current, required: track.required })}</span>
        )}
      </span>
      {track.hintKey !== undefined && track.hintKey !== "" ? (
        <span className="hud-quest__hint" data-testid="hud-quest-hint">
          {resolve(track.hintKey)}
        </span>
      ) : null}
    </button>
  );
}
