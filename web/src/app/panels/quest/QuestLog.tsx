// 任务日志列表（UI-QUEST-001）：一个页签里的已接任务，显示标题、状态、追踪中与红点（只在可提交任务上，04_ux/02 §8）。
import type { ReactElement } from "react";
import { tq } from "../../../i18n/quest";
import { showsRedDot, type QuestEntry } from "./quest-model";

export interface QuestLogProps {
  readonly entries: readonly QuestEntry[];
  readonly selectedId: string | null;
  readonly seen: ReadonlySet<string>;
  readonly resolve: (key: string) => string;
  readonly onSelect: (questId: string) => void;
  /** 列表为空时写在列表区的说明（全部为空写用途与获得路径，单个页签为空写这一类没有）。 */
  readonly emptyText: string;
}

export function QuestLog({ entries, selectedId, seen, resolve, onSelect, emptyText }: QuestLogProps): ReactElement {
  if (entries.length === 0) return <p className="quest__note">{emptyText}</p>;
  return (
    <ul className="quest__list" aria-label={tq("loc.ui.quest.list")}>
      {entries.map((q) => (
        <li key={q.questId} data-quest-id={q.questId} data-selected={q.questId === selectedId ? "" : undefined}>
          <button type="button" className="quest-row" aria-pressed={q.questId === selectedId} onClick={() => onSelect(q.questId)}>
            <span className="quest-row__title">
              {resolve(q.titleKey)}
              {showsRedDot(q, seen) ? <span className="ui-red-dot" data-red-dot="" aria-hidden="true" /> : null}
            </span>
            <span className="quest-row__meta">
              <span className="quest-row__state" data-state={q.state}>
                {tq(`loc.ui.quest.state.${q.state}`)}
              </span>
              {q.tracked ? <span className="quest-row__tracked">{tq("loc.ui.quest.tracking")}</span> : null}
            </span>
          </button>
        </li>
      ))}
    </ul>
  );
}
