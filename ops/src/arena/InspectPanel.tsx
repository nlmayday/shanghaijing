// 只读查询（InspectCharacter）：是否测试账号、境界与修为、钱包、物品、任务。
import type { JsonObject } from "@bufbuild/protobuf";
import type { ReactNode } from "react";
import { ARENA_TEXT as T } from "../i18n/arena";
import { ArenaResult, list, Table, text, yesNo, type ArenaState } from "./ui";

function objectives(q: JsonObject): string {
  return list(q.objectives)
    .map((o) => `${text(o.objectiveId)} ${text(o.progress ?? 0)}/${text(o.target ?? 0)}`)
    .join(", ");
}

function InspectView({ json }: { json: JsonObject }): ReactNode {
  const assets = typeof json.assets === "object" && json.assets !== null && !Array.isArray(json.assets) ? json.assets : {};
  return (
    <div className="range-tab">
      <Table
        head={[T.testAccount, T.accountId, T.node, T.cultivation]}
        rows={[[yesNo(json.testAccount), text(json.accountId), text(json.node ?? 0), text(json.cultivation ?? 0)]]}
      />
      <h3>{T.wallets}</h3>
      <Table head={[T.currency, T.balance, T.reserved]} rows={list(assets.wallets).map((w) => [text(w.currencyId), text(w.balance ?? 0), text(w.reserved ?? 0)])} />
      <h3>{T.items}</h3>
      <Table
        head={[T.template, T.quality, T.itemLevel, T.testMarked]}
        rows={list(assets.items).map((i) => [text(i.templateId), text(i.qualityId), text(i.itemLevel ?? 0), yesNo(i.testMarked)])}
      />
      <h3>{T.stacks}</h3>
      <Table head={[T.template, T.amount, T.testMarked]} rows={list(assets.stacks).map((s) => [text(s.templateId), text(s.amount ?? 0), yesNo(s.testMarked)])} />
      <h3>{T.quests}</h3>
      <Table head={[T.questId, T.questState, T.objectives]} rows={list(json.quests).map((q) => [text(q.questId), text(q.state), objectives(q)])} />
    </div>
  );
}

export function InspectPanel({ state }: { state: ArenaState }): ReactNode {
  return <ArenaResult state={state}>{(json) => <InspectView json={json} />}</ArenaResult>;
}
