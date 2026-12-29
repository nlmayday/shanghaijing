// “观测”页签：结算明细逐步项（TR-14）、属性来源（TR-15）、统计（TR-17，只做明细里的生命伤害合计）、事件流（TR-19）。
import type { JsonObject, JsonValue } from "@bufbuild/protobuf";
import { useEffect, useRef, useState, type ReactNode } from "react";
import { RANGE_TEXT } from "../i18n/range";
import { gm, stream } from "./api";
import { characterTarget, type TabProps } from "./tab";
import { Act, CallView, Input, splitList, useCall } from "./ui";

function objects(v: JsonValue | undefined): JsonObject[] {
  return Array.isArray(v) ? (v.filter((e) => typeof e === "object" && e !== null && !Array.isArray(e)) as JsonObject[]) : [];
}

function Details({ json }: { json: JsonObject }): ReactNode {
  const ds = objects(json.details);
  if (ds.length === 0) return <p className="result-empty">{RANGE_TEXT.noDetails}</p>;
  const total = ds.reduce((s, d) => s + Number(d.hpDamage ?? 0), 0);
  return (
    <div>
      <p>
        {RANGE_TEXT.totalDamage} <code>{total}</code> · {RANGE_TEXT.hits} <code>{ds.length}</code>
      </p>
      {ds.map((d) => (
        <details key={String(d.settlementId)} className="range-detail">
          <summary>
            <code>#{String(d.settlementId)}</code> {String(d.skillId ?? d.effectId ?? "")} → {String(d.targetEntityId ?? "")} ={" "}
            <strong>{String(d.final ?? "0")}</strong> {d.critical ? "!" : ""}
          </summary>
          <table className="result-table">
            <thead>
              <tr>
                <th>{RANGE_TEXT.terms}</th>
                <th>×</th>
                <th>+</th>
                <th>=</th>
              </tr>
            </thead>
            <tbody>
              {objects(d.terms).map((t, i) => (
                <tr key={i}>
                  <td>{String(t.step ?? "")}</td>
                  <td>{String(t.factor ?? "")}</td>
                  <td>{String(t.add ?? "")}</td>
                  <td>{String(t.valueAfter ?? "")}</td>
                </tr>
              ))}
            </tbody>
          </table>
          <p className="page-note">
            {String(d.formulaVersion ?? "")} · {String(d.configHash ?? "")} · rng {String(d.rngEventId ?? "")}
          </p>
        </details>
      ))}
    </div>
  );
}

function Sources({ json }: { json: JsonObject }): ReactNode {
  return (
    <table className="result-table">
      <tbody>
        {objects(json.stats).flatMap((s) => [
          <tr key={String(s.statId)}>
            <th>{String(s.statId)}</th>
            <td>{String(s.combatValue ?? s.permanentValue ?? "0")}</td>
            <td>{s.overflow ? `${RANGE_TEXT.overflow} ${String(s.overflow)}` : ""}</td>
          </tr>,
          ...objects(s.sources).map((src, i) => (
            <tr key={`${String(s.statId)}-${i}`} className={src.isOverflowRow ? "range-overflow" : undefined}>
              <td>{String(src.sourceId ?? "")}</td>
              <td>{String(src.effectiveValue ?? "0")}</td>
              <td>{String(src.group ?? "")}</td>
            </tr>
          )),
        ])}
      </tbody>
    </table>
  );
}

function Events({ conn, session }: TabProps): ReactNode {
  const [filter, setFilter] = useState("");
  const [lines, setLines] = useState<readonly JsonObject[]>([]);
  const [err, setErr] = useState("");
  const abort = useRef<AbortController | null>(null);
  useEffect(() => () => abort.current?.abort(), []);
  const start = (): void => {
    if (!session) return;
    const ctl = new AbortController();
    abort.current = ctl;
    setErr("");
    const body = { mapInstanceId: session.instance, names: splitList(filter) };
    void stream(conn, "SubscribeCombatEvents", body, (j) => setLines((prev) => [...prev, ...objects(j.events)]), ctl.signal).then((r) => {
      if (!r.ok) setErr(`${r.code} ${r.detail}`);
      abort.current = null;
    });
  };
  return (
    <section className="range-block">
      <Input id="event-filter" label={RANGE_TEXT.eventFilter} value={filter} onChange={setFilter} />
      <div className="range-row">
        <Act label={RANGE_TEXT.startEvents} disabled={!session} onClick={start} />
        <Act label={RANGE_TEXT.stopEvents} disabled={!session} onClick={() => abort.current?.abort()} />
      </div>
      {err ? <p className="result result-error">{err}</p> : null}
      {lines.length === 0 ? (
        <p className="result-empty">{RANGE_TEXT.noEvents}</p>
      ) : (
        <ol className="range-events">
          {lines.map((e) => (
            <li key={String(e.seq)}>
              <code>{String(e.seq)}</code> {String(e.name ?? "")} {String(e.skillId ?? e.statusId ?? e.effectId ?? "")} {String(e.subjectEntityId ?? "")}
            </li>
          ))}
        </ol>
      )}
    </section>
  );
}

export function ObserveTab(props: TabProps): ReactNode {
  const { conn, session } = props;
  const [details, fireDetails] = useCall();
  const [sources, fireSources] = useCall();
  const off = !session;
  return (
    <div className="range-tab">
      <section className="range-block">
        <h3>{RANGE_TEXT.details}</h3>
        <Act label={RANGE_TEXT.refreshDetails} disabled={off} onClick={() => void fireDetails(() => gm(conn, "GetSettlementDetails", { mapInstanceId: session?.instance ?? "" }))} />
        <CallView state={details} disabled={off}>
          {details.kind === "ok" ? <Details json={details.json} /> : null}
        </CallView>
      </section>
      <section className="range-block">
        <h3>{RANGE_TEXT.attrSources}</h3>
        <Act
          label={RANGE_TEXT.loadSources}
          disabled={off || session?.characterId === ""}
          onClick={() => void fireSources(() => gm(conn, "GetAttributeSources", { target: characterTarget(session?.characterId ?? ""), layer: "ATTRIBUTE_LAYER_COMBAT" }))}
        />
        <CallView state={sources} disabled={off}>
          {sources.kind === "ok" ? <Sources json={sources.json} /> : null}
        </CallView>
      </section>
      <h3>{RANGE_TEXT.events}</h3>
      <Events {...props} />
      <p className="page-note">{RANGE_TEXT.timelineTodo}</p>
    </div>
  );
}
