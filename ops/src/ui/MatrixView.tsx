// 战斗矩阵总览（试玩第 16 步）：每格一块，判定用不同标记区分（通过、越观察线、触及阻塞线），
// 点开看分项指标；完整报告从响应的 reportUrl 下载。只显示接口给的值，不做计算。
import type { JsonObject, JsonValue } from "@bufbuild/protobuf";
import { useState, type ReactNode } from "react";
import { formatValue } from "../api/format";
import { TEXT } from "../i18n/zh";

export interface MatrixViewProps {
  readonly response: JsonObject;
}

const VERDICT_MARKS: Readonly<Record<string, string>> = {
  VERDICT_PASS: TEXT.verdictPass,
  VERDICT_OUTSIDE_OBSERVE: TEXT.verdictObserve,
  VERDICT_BLOCKING: TEXT.verdictBlock,
};

function isObject(v: JsonValue | undefined): v is JsonObject {
  return typeof v === "object" && v !== null && !Array.isArray(v);
}

function text(v: JsonValue | undefined): string {
  return typeof v === "string" || typeof v === "number" ? String(v) : "";
}

/** 分项指标：嵌套对象展开成“键.子键”。 */
function flatten(obj: JsonObject, prefix = ""): [string, JsonValue][] {
  return Object.entries(obj).flatMap(([k, v]): [string, JsonValue][] =>
    isObject(v) ? flatten(v, `${prefix}${k}.`) : v === undefined ? [] : [[`${prefix}${k}`, v]],
  );
}

function CellDetail({ cell }: { cell: JsonObject }): ReactNode {
  const metrics = isObject(cell.metrics) ? cell.metrics : {};
  const rows = flatten(metrics);
  return (
    <div className="cell-detail" data-testid="cell-detail">
      <h3>
        {text(cell.cellId)} · {VERDICT_MARKS[text(cell.verdict)] ?? text(cell.verdict)}
        {cell.failureReason ? ` · ${text(cell.failureReason)}` : ""}
      </h3>
      <dl>
        {rows.map(([k, v]) => (
          <div key={k} className="tree-row">
            <dt className="tree-key">{k}</dt>
            <dd className="tree-value">{formatValue(k.split(".").pop() ?? k, v)}</dd>
          </div>
        ))}
      </dl>
    </div>
  );
}

export function MatrixView({ response }: MatrixViewProps): ReactNode {
  const cells = Array.isArray(response.cells) ? response.cells.filter(isObject) : [];
  const [open, setOpen] = useState<string | undefined>(undefined);
  const reportUrl = text(response.reportUrl);
  const selected = cells.find((c) => text(c.cellId) === open);
  return (
    <div className="matrix-view">
      {reportUrl !== "" && (
        <a className="report-link btn" href={reportUrl} download>
          {TEXT.downloadReport}
        </a>
      )}
      <div className="matrix-grid">
        {cells.map((c) => {
          const id = text(c.cellId);
          const verdict = text(c.verdict);
          return (
            <button
              type="button"
              key={id}
              className="matrix-cell"
              data-cell-id={id}
              data-verdict={verdict}
              aria-pressed={open === id}
              title={id}
              onClick={() => setOpen(open === id ? undefined : id)}
            >
              <span className="verdict-mark">{VERDICT_MARKS[verdict] ?? verdict}</span>
              <span className="cell-name">{text(c.manualId)}</span>
              <span className="cell-band">{text(c.band).replace("BUILD_BAND_", "")}</span>
            </button>
          );
        })}
      </div>
      {selected && <CellDetail cell={selected} />}
    </div>
  );
}
