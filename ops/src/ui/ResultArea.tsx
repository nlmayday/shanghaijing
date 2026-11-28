// 结果区：加载、空、正常、错误、禁用五种状态（AGENTS.md §7；NFR-UX-003）。
import type { JsonObject, JsonValue } from "@bufbuild/protobuf";
import type { ReactNode } from "react";
import type { ResultState } from "../api/client";
import { formatValue } from "../api/format";
import { fromUnit } from "../api/units";
import { TEXT } from "../i18n/zh";

function isObject(v: JsonValue): v is JsonObject {
  return typeof v === "object" && v !== null && !Array.isArray(v);
}

function Rows({ obj }: { obj: JsonObject }): ReactNode {
  return Object.entries(obj).map(([k, v]) => {
    if (v === undefined) return null;
    if (Array.isArray(v) && v.length > 0 && v.every(isObject)) {
      return (
        <div className="tree-group" key={k}>
          <div className="tree-key">{k}</div>
          <ObjectTable rows={v as JsonObject[]} />
        </div>
      );
    }
    if (isObject(v)) {
      return (
        <div className="tree-group" key={k}>
          <div className="tree-key">{k}</div>
          <div className="tree-nested">
            <Rows obj={v} />
          </div>
        </div>
      );
    }
    return (
      <div className="tree-row" key={k}>
        <span className="tree-key">{k}</span>
        <span className="tree-value">{Array.isArray(v) ? v.map((e) => formatValue(k, e)).join(", ") : formatValue(k, v)}</span>
      </div>
    );
  });
}

/** 布尔列：有值的格全是布尔。proto3 不输出 false，这类列的缺省格即“否”。 */
function boolColumns(rows: readonly JsonObject[], cols: readonly string[]): ReadonlySet<string> {
  return new Set(cols.filter((c) => rows.some((r) => r[c] !== undefined) && rows.every((r) => r[c] === undefined || typeof r[c] === "boolean")));
}

function ObjectTable({ rows }: { rows: readonly JsonObject[] }): ReactNode {
  const cols = Array.from(new Set(rows.flatMap((r) => Object.keys(r))));
  const bools = boolColumns(rows, cols);
  return (
    <div className="table-wrap">
      <table className="result-table">
        <thead>
          <tr>
            {cols.map((c) => (
              <th key={c}>{c}</th>
            ))}
          </tr>
        </thead>
        <tbody>
          {rows.map((r, i) => (
            <tr key={i}>
              {cols.map((c) => {
                const v = r[c] ?? (bools.has(c) ? false : undefined);
                return <td key={c}>{v === undefined ? "" : isObject(v) || Array.isArray(v) ? JSON.stringify(v) : formatValue(c, v)}</td>;
              })}
            </tr>
          ))}
        </tbody>
      </table>
    </div>
  );
}

/** 去掉 meta（在页头单独显示）后的响应。 */
function withoutMeta(resp: JsonObject): JsonObject {
  const { meta: _meta, ...rest } = resp;
  return rest;
}

export function ResultArea({ state, children }: { state: ResultState; children?: ReactNode }): ReactNode {
  switch (state.kind) {
    case "empty":
      return <div className="result result-empty" data-state="empty">{TEXT.stateEmpty}</div>;
    case "loading":
      return (
        <div className="result result-loading" data-state="loading" aria-busy="true">
          {TEXT.stateLoading}
          {state.progressBps !== undefined ? ` ${fromUnit(state.progressBps, "percent")}%` : ""}
        </div>
      );
    case "error":
      return (
        <div className="result result-error" data-state="error" role="alert">
          <strong>{TEXT.stateError}</strong>
          <code>{state.code}</code>
          <p>{state.detail}</p>
        </div>
      );
    case "disabled":
      return (
        <div className="result result-disabled" data-state="disabled">
          <strong>{TEXT.stateDisabled}</strong>
          <p>{state.detail}</p>
        </div>
      );
    case "ok":
      return (
        <div className="result result-ok" data-state="ok">
          {children}
          <Rows obj={withoutMeta(state.response)} />
        </div>
      );
  }
}
