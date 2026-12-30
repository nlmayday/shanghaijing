// GM 测试页（P2-D09）的小控件：一次调用的状态（空、加载、正常、错误）、输入框、多行框。样式沿用工作台类名。
import type { JsonObject } from "@bufbuild/protobuf";
import { useCallback, useState, type ReactNode } from "react";
import { ARENA_FIELD_ERRORS, ARENA_TEXT } from "../i18n/arena";
import { arenaCall, type ArenaCtx } from "./api";
import { commandFailure, FormError } from "./forms";

export type ArenaState =
  | { readonly kind: "empty" }
  | { readonly kind: "loading" }
  | { readonly kind: "ok"; readonly json: JsonObject }
  | { readonly kind: "error"; readonly status: number; readonly code: string; readonly detail: string };

export interface PanelProps {
  readonly ctx: ArenaCtx;
  readonly characterId: string;
}

type Run = (method: string, build: () => JsonObject, onOk?: (json: JsonObject) => void) => Promise<void>;

/** 一次 GM 调用：先拼请求（字段错直接显示，不调接口），回复里资产命令被拒也按错误显示。 */
export function useArena(ctx: ArenaCtx): [ArenaState, Run] {
  const [state, setState] = useState<ArenaState>({ kind: "empty" });
  const run = useCallback<Run>(
    async (method, build, onOk) => {
      let body: JsonObject;
      try {
        body = build();
      } catch (e) {
        if (!(e instanceof FormError)) throw e;
        setState({ kind: "error", status: 0, code: "", detail: ARENA_FIELD_ERRORS[e.field] ?? e.field });
        return;
      }
      setState({ kind: "loading" });
      const r = await arenaCall(ctx, method, body);
      if (!r.ok) {
        setState({ kind: "error", status: r.status, code: r.code, detail: r.detail });
        return;
      }
      const failed = commandFailure(r.json);
      if (failed) {
        setState({ kind: "error", status: 200, code: failed.code, detail: failed.detail });
        return;
      }
      onOk?.(r.json);
      setState({ kind: "ok", json: r.json });
    },
    [ctx],
  );
  return [state, run];
}

interface ResultProps {
  readonly state: ArenaState;
  /** HTTP 409 时附加的提示（改名清单变化）。 */
  readonly conflictText?: string;
  readonly children?: (json: JsonObject) => ReactNode;
}

function ErrorView({ state, conflictText }: { state: Extract<ArenaState, { kind: "error" }>; conflictText?: string }): ReactNode {
  return (
    <div className="result result-error" data-state="error" role="alert">
      {state.code.includes("GM_NOT_TEST_ACCOUNT") ? <p>{ARENA_TEXT.rejectedNotTest}</p> : null}
      {state.status === 409 && conflictText ? <p>{conflictText}</p> : null}
      {state.status > 0 ? (
        <p>
          {ARENA_TEXT.httpStatus} <code>{state.status}</code> {state.code ? <code>{state.code}</code> : null}
        </p>
      ) : null}
      {state.detail ? <p className="range-pre">{state.detail}</p> : null}
    </div>
  );
}

/** 调用结果：错误原样显示 HTTP 状态、错误码与服务端原文；正常时按 children 展示，并附原始回复。 */
export function ArenaResult({ state, conflictText, children }: ResultProps): ReactNode {
  switch (state.kind) {
    case "empty":
      return <div className="result result-empty" data-state="empty">{ARENA_TEXT.stateEmpty}</div>;
    case "loading":
      return <div className="result result-loading" data-state="loading" aria-busy="true">{ARENA_TEXT.stateLoading}</div>;
    case "error":
      return <ErrorView state={state} conflictText={conflictText} />;
    case "ok":
      return (
        <div className="result result-ok" data-state="ok">
          {children?.(state.json)}
          <details className="range-detail">
            <summary>{ARENA_TEXT.rawJson}</summary>
            <pre className="range-pre">{JSON.stringify(state.json, null, 2)}</pre>
          </details>
        </div>
      );
  }
}

interface FieldProps {
  readonly id: string;
  readonly label: string;
  readonly value: string;
  readonly onChange: (v: string) => void;
  readonly type?: "text" | "password";
  readonly multiline?: boolean;
}

export function Field({ id, label, value, onChange, type = "text", multiline }: FieldProps): ReactNode {
  return (
    <label className="field" htmlFor={id}>
      <span className="field-label">{label}</span>
      {multiline ? (
        <textarea id={id} className="arena-text" value={value} onChange={(e) => onChange(e.target.value)} />
      ) : (
        <input id={id} type={type} value={value} autoComplete={type === "password" ? "off" : undefined} onChange={(e) => onChange(e.target.value)} />
      )}
    </label>
  );
}

/** 简单表格：表头与行都是文本。 */
export function Table({ head, rows }: { head: readonly string[]; rows: readonly (readonly ReactNode[])[] }): ReactNode {
  return (
    <table className="result-table">
      <thead>
        <tr>
          {head.map((h) => (
            <th key={h}>{h}</th>
          ))}
        </tr>
      </thead>
      <tbody>
        {rows.map((r, i) => (
          <tr key={i}>
            {r.map((c, j) => (
              <td key={j}>{c}</td>
            ))}
          </tr>
        ))}
      </tbody>
    </table>
  );
}

export function yesNo(v: unknown): string {
  return v === true ? ARENA_TEXT.yes : ARENA_TEXT.no;
}

export function list(v: unknown): JsonObject[] {
  return Array.isArray(v) ? v.filter((x): x is JsonObject => typeof x === "object" && x !== null && !Array.isArray(x)) : [];
}

export function text(v: unknown): string {
  return v === undefined || v === null ? "" : String(v);
}
