// 试验场页的小控件：调用状态（空、加载、正常、错误、禁用）、输入框、动作按钮。样式沿用工作台的类名。
import type { JsonObject } from "@bufbuild/protobuf";
import { useCallback, useState, type ReactNode } from "react";
import { RANGE_TEXT } from "../i18n/range";
import type { Reply } from "./api";

export type CallState =
  | { readonly kind: "empty" }
  | { readonly kind: "loading" }
  | { readonly kind: "ok"; readonly json: JsonObject }
  | { readonly kind: "error"; readonly code: string; readonly detail: string; readonly status?: number };

/** 一次调用的状态与触发函数；ok 时把回复交给 onOk。 */
export function useCall(): [CallState, (run: () => Promise<Reply>, onOk?: (json: JsonObject) => void) => Promise<void>] {
  const [state, setState] = useState<CallState>({ kind: "empty" });
  const fire = useCallback(async (run: () => Promise<Reply>, onOk?: (json: JsonObject) => void) => {
    setState({ kind: "loading" });
    const r = await run();
    if (!r.ok) {
      setState(r.status === undefined ? { kind: "error", code: r.code, detail: r.detail } : { kind: "error", code: r.code, detail: r.detail, status: r.status });
      return;
    }
    onOk?.(r.json);
    setState({ kind: "ok", json: r.json });
  }, []);
  return [state, fire];
}

interface CallViewProps {
  readonly state: CallState;
  readonly disabled?: boolean;
  /** 正常状态下的展示；不给则显示回复的 JSON。 */
  readonly children?: ReactNode;
}

export function CallView({ state, disabled, children }: CallViewProps): ReactNode {
  if (disabled) return <div className="result result-disabled" data-state="disabled">{RANGE_TEXT.stateDisabled}</div>;
  switch (state.kind) {
    case "empty":
      return <div className="result result-empty" data-state="empty">{RANGE_TEXT.stateEmpty}</div>;
    case "loading":
      return <div className="result result-loading" data-state="loading" aria-busy="true">{RANGE_TEXT.stateLoading}</div>;
    case "error":
      return (
        <div className="result result-error" data-state="error" role="alert">
          {state.status === undefined ? null : <code>{`HTTP ${state.status}`}</code>} <code>{state.code}</code>
          <p className="range-pre">{state.detail}</p>
        </div>
      );
    case "ok":
      return (
        <div className="result result-ok" data-state="ok">
          {children ?? <pre className="range-pre">{JSON.stringify(state.json, null, 2)}</pre>}
        </div>
      );
  }
}

interface InputProps {
  readonly id: string;
  readonly label: string;
  readonly value: string;
  readonly onChange: (v: string) => void;
  readonly type?: "text" | "password";
}

export function Input({ id, label, value, onChange, type = "text" }: InputProps): ReactNode {
  return (
    <label className="field" htmlFor={id}>
      <span className="field-label">{label}</span>
      <input id={id} type={type} value={value} onChange={(e) => onChange(e.target.value)} />
    </label>
  );
}

interface ActProps {
  readonly label: string;
  readonly onClick: () => void;
  readonly disabled?: boolean;
  readonly primary?: boolean;
  /** 悬停提示（例如为什么置灰）。 */
  readonly title?: string;
}

export function Act({ label, onClick, disabled, primary, title }: ActProps): ReactNode {
  return (
    <button type="button" className={primary ? "btn btn-primary" : "btn"} disabled={disabled} title={title} onClick={onClick}>
      {label}
    </button>
  );
}

/** 逗号分隔的文本拆成去空白的非空列表。 */
export function splitList(v: string): string[] {
  return v
    .split(",")
    .map((s) => s.trim())
    .filter(Boolean);
}

/** 可选整数输入：空串不发（字符串形式，protojson 的 64 位整数也收字符串）。 */
export function optionalInt(v: string): string | undefined {
  const t = v.trim();
  return /^-?\d+$/.test(t) ? t : undefined;
}
