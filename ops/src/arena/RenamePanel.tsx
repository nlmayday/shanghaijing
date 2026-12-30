// 测试角色改名（RenameTestCharacters，普通 JSON 路由，snake_case）：先演练，确认清单后带清单哈希执行；清单变化回 409。
import type { JsonObject } from "@bufbuild/protobuf";
import { useState, type ReactNode } from "react";
import { ARENA_TEXT as T } from "../i18n/arena";
import { buildRename } from "./forms";
import { ArenaResult, list, Table, text, useArena, yesNo, type PanelProps } from "./ui";

function PlanView({ json }: { json: JsonObject }): ReactNode {
  const counts = typeof json.counts === "object" && json.counts !== null && !Array.isArray(json.counts) ? json.counts : {};
  return (
    <div className="range-tab">
      <p>
        {T.mode} <code>{text(json.mode)}</code> · {T.planHash} <code>{text(json.plan_hash)}</code>
      </p>
      <Table
        head={[T.accountName, T.characterId, T.oldName, T.newName, T.online, T.status]}
        rows={list(json.entries).map((e) => [text(e.account_name), text(e.character_id), text(e.old_name), text(e.new_name), yesNo(e.online), text(e.status)])}
      />
      <p>
        {T.counts}{" "}
        <code>
          {Object.entries(counts)
            .map(([k, v]) => `${k}=${text(v)}`)
            .join(" ")}
        </code>
      </p>
    </div>
  );
}

export function RenamePanel({ ctx }: PanelProps): ReactNode {
  const [plan, setPlan] = useState<string | undefined>();
  const [state, run] = useArena(ctx);
  const dryRun = (): void => {
    setPlan(undefined);
    void run("RenameTestCharacters", () => buildRename(undefined), (json) => setPlan(text(json.plan_hash) || undefined));
  };
  const execute = (): void => {
    if (plan === undefined) return;
    const hash = plan;
    setPlan(undefined);
    void run("RenameTestCharacters", () => buildRename(hash));
  };
  return (
    <div className="range-tab">
      <p className="page-note">{T.renameNote}</p>
      <div className="range-row">
        <button type="button" className="btn" onClick={dryRun}>
          {T.dryRun}
        </button>
        <button type="button" className="btn btn-primary" disabled={plan === undefined} onClick={execute}>
          {T.execute}
        </button>
      </div>
      <ArenaResult state={state} conflictText={T.planChanged}>
        {(json) => <PlanView json={json} />}
      </ArenaResult>
    </div>
  );
}
