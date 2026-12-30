// 任务跳转（SetTestQuestState）：只走任务状态机允许的三条边。
import { useState, type ReactNode } from "react";
import { ARENA_TEXT as T } from "../i18n/arena";
import { newRequestId } from "./api";
import { buildQuest } from "./forms";
import { ArenaResult, Field, text, useArena, type PanelProps } from "./ui";

/** 服务端支持的目标状态（05_technology/02 §10 的状态名）。 */
const TARGETS = ["ACTIVE", "COMPLETABLE", "ABANDONED"] as const;

export function QuestPanel({ ctx, characterId }: PanelProps): ReactNode {
  const [questId, setQuestId] = useState("");
  const [target, setTarget] = useState<string>(TARGETS[0]);
  const [state, run] = useArena(ctx);
  const go = (): void => {
    void run("SetTestQuestState", () => buildQuest(characterId, questId, target, newRequestId("quest")));
  };
  return (
    <div className="range-tab">
      <p className="page-note">{T.questEdges}</p>
      <div className="range-row">
        <Field id="q-id" label={T.questId} value={questId} onChange={setQuestId} />
        <label className="field" htmlFor="q-state">
          <span className="field-label">{T.targetState}</span>
          <select id="q-state" value={target} onChange={(e) => setTarget(e.target.value)}>
            {TARGETS.map((s) => (
              <option key={s} value={s}>
                {s}
              </option>
            ))}
          </select>
        </label>
        <button type="button" className="btn btn-primary" onClick={go}>
          {T.setQuest}
        </button>
      </div>
      <ArenaResult state={state}>
        {(json) => (
          <p>
            {T.questState} <code>{`${text(json.fromState)} → ${text(json.toState)}`}</code>
          </p>
        )}
      </ArenaResult>
    </div>
  );
}
