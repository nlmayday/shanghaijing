// “用例”页签（TR-25、架构 §7）：保存为用例、页面重放用例、导出与上传重放记录。
import type { JsonObject } from "@bufbuild/protobuf";
import { useState, type ReactNode } from "react";
import { RANGE_TEXT } from "../i18n/range";
import { decodeBytes, encodeBytes, gm, readText, saveCase } from "./api";
import type { TabProps } from "./tab";
import { Act, CallView, Input, optionalInt, useCall } from "./ui";

function Warnings({ json }: { json: JsonObject }): ReactNode {
  const ws = Array.isArray(json.warnings) ? json.warnings.map(String) : [];
  if (ws.length === 0) return null;
  return (
    <div>
      <span className="field-label">{RANGE_TEXT.warnings}</span>
      <ul>
        {ws.map((w) => (
          <li key={w}>{w}</li>
        ))}
      </ul>
    </div>
  );
}

function pickFile(f: File | undefined, set: (t: string) => void): void {
  if (f) void readText(f).then(set);
}

function SaveCase({ conn, session, download }: TabProps): ReactNode {
  const [caseId, setCaseId] = useState("");
  const [note, setNote] = useState("");
  const [band, setBand] = useState("");
  const [state, fire] = useCall();
  const off = !session;
  const save = (): void => {
    if (!session) return;
    const bp = optionalInt(band);
    const req: JsonObject = { caseId, ...(note ? { note } : {}), ...(bp ? { dpsBandBps: Number(bp) } : {}) };
    void fire(
      () => saveCase(conn, session.instance, req),
      (json) => download(String(json.fileName ?? `${caseId}.testcase.yaml`), String(json.caseYaml ?? "")),
    );
  };
  return (
    <section className="range-block">
      <Input id="case-id" label={RANGE_TEXT.caseId} value={caseId} onChange={setCaseId} />
      <Input id="case-note" label={RANGE_TEXT.caseNote} value={note} onChange={setNote} />
      <Input id="case-band" label={RANGE_TEXT.dpsBandBps} value={band} onChange={setBand} />
      <Act label={RANGE_TEXT.saveCase} primary disabled={off || caseId === ""} onClick={save} />
      <CallView state={state} disabled={off}>
        {state.kind === "ok" ? (
          <div>
            <code>{String(state.json.fileName ?? "")}</code>
            <Warnings json={state.json} />
          </div>
        ) : null}
      </CallView>
    </section>
  );
}

// RunRangeCase 只在本机试验场装配（总指挥 2026-12-29：开发机不装配），开发机模式直接置灰。
function RunCase({ conn, session }: TabProps): ReactNode {
  const localOnly = conn.kind !== "local";
  const [text, setText] = useState("");
  const [state, fire] = useCall();
  const off = !session;
  const pick = (f: File | undefined): void => {
    if (f) void readText(f).then(setText);
  };
  return (
    <section className="range-block">
      <label className="field" htmlFor="case-file">
        <span className="field-label">{RANGE_TEXT.caseFile}</span>
        <input id="case-file" type="file" accept=".yaml,.yml" onChange={(e) => pick(e.target.files?.[0])} />
      </label>
      <Act
        label={RANGE_TEXT.runCase}
        primary
        disabled={off || localOnly || text === ""}
        title={localOnly ? RANGE_TEXT.localOnly : undefined}
        onClick={() => void fire(() => gm(conn, "RunRangeCase", { caseYaml: text }))}
      />
      <CallView state={state} disabled={off}>
        {state.kind === "ok" ? (
          <div>
            <p data-testid="case-verdict">
              {RANGE_TEXT.verdict} <strong>{String(state.json.verdict ?? "")}</strong> <code>{String(state.json.id ?? "")}</code>
            </p>
            {state.json.error ? <p className="range-pre">{String(state.json.error)}</p> : null}
            <Warnings json={state.json} />
          </div>
        ) : null}
      </CallView>
    </section>
  );
}

function ExportRecord({ conn, session, download }: TabProps): ReactNode {
  const [state, fire] = useCall();
  const off = !session;
  const run = (): void => {
    if (!session) return;
    void fire(
      () => gm(conn, "ExportRangeRecord", { mapInstanceId: session.instance }),
      (json) => download(`${session.instance.replace(/[^\w.-]/g, "_")}.range-record.json`, decodeBytes(String(json.record ?? ""))),
    );
  };
  return (
    <section className="range-block">
      <Act label={RANGE_TEXT.exportRecord} primary disabled={off} onClick={run} />
      <CallView state={state} disabled={off}>
        {state.kind === "ok" ? (
          <p>
            <code>{String(state.json.configHash ?? "")}</code> {String(state.json.inputs ?? "")}
          </p>
        ) : null}
      </CallView>
    </section>
  );
}

function ReplayRecord({ conn, session }: TabProps): ReactNode {
  const [text, setText] = useState("");
  const [state, fire] = useCall();
  const off = !session;
  return (
    <section className="range-block">
      <label className="field" htmlFor="record-file">
        <span className="field-label">{RANGE_TEXT.recordFile}</span>
        <input id="record-file" type="file" accept=".json" onChange={(e) => pickFile(e.target.files?.[0], setText)} />
      </label>
      <Act label={RANGE_TEXT.replayRecord} disabled={off || text === ""} onClick={() => void fire(() => gm(conn, "ReplayRangeRecord", { record: encodeBytes(text) }))} />
      <CallView state={state} disabled={off}>
        {state.kind === "ok" ? (
          <p>
            {RANGE_TEXT.details} {Array.isArray(state.json.details) ? state.json.details.length : 0} · {RANGE_TEXT.events}{" "}
            {Array.isArray(state.json.events) ? state.json.events.length : 0}
            {state.json.configMismatch ? ` · ${RANGE_TEXT.configMismatch}` : ""}
          </p>
        ) : null}
      </CallView>
    </section>
  );
}

export function CaseTab(props: TabProps): ReactNode {
  return (
    <div className="range-tab">
      <SaveCase {...props} />
      <RunCase {...props} />
      <ExportRecord {...props} />
      <ReplayRecord {...props} />
    </div>
  );
}
