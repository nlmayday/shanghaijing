// 掉落抽样（SampleLoot）：只算不落库，按维度显示分布。基线对比看 make loot-check 的报告。
import type { JsonObject } from "@bufbuild/protobuf";
import { useState, type ReactNode } from "react";
import { ARENA_TEXT as T } from "../i18n/arena";
import { buildSample, groupCells } from "./forms";
import { ArenaResult, Field, Table, text, useArena, type PanelProps } from "./ui";

function SampleView({ json }: { json: JsonObject }): ReactNode {
  return (
    <div className="range-tab">
      <Table
        head={[T.monsterId, T.node, T.deaths, T.spiritStone, T.cultivationTotal, T.configHash]}
        rows={[
          [
            text(json.monsterId),
            text(json.node ?? 0),
            text(json.deaths ?? 0),
            `${text(json.spiritStoneTotal ?? 0)} / ${text(json.spiritStoneMin ?? 0)} / ${text(json.spiritStoneMax ?? 0)}`,
            text(json.cultivationTotal ?? 0),
            text(json.configHash),
          ],
        ]}
      />
      {groupCells(json).map((g) => (
        <section key={g.dimension}>
          <h3>{g.dimension}</h3>
          <Table head={[T.key, T.count, T.share]} rows={g.rows.map((r) => [r.key, String(r.count), r.share])} />
        </section>
      ))}
    </div>
  );
}

export function LootPanel({ ctx }: PanelProps): ReactNode {
  const [monsterId, setMonsterId] = useState("");
  const [seedFrom, setSeedFrom] = useState("");
  const [count, setCount] = useState("");
  const [node, setNode] = useState("");
  const [state, run] = useArena(ctx);
  const sample = (): void => {
    void run("SampleLoot", () => buildSample({ monsterId, seedFrom, count, node }));
  };
  return (
    <div className="range-tab">
      <p className="page-note">{T.baselineNote}</p>
      <div className="range-row">
        <Field id="l-mon" label={T.monsterId} value={monsterId} onChange={setMonsterId} />
        <Field id="l-seed" label={T.seedFrom} value={seedFrom} onChange={setSeedFrom} />
        <Field id="l-count" label={T.count} value={count} onChange={setCount} />
        <Field id="l-node" label={T.nodeOptional} value={node} onChange={setNode} />
        <button type="button" className="btn btn-primary" onClick={sample}>
          {T.sample}
        </button>
      </div>
      <ArenaResult state={state}>{(json) => <SampleView json={json} />}</ArenaResult>
    </div>
  );
}
