// 参数覆盖面板（试玩清单第 20 步）：覆盖项只随本次请求发送，服务端不写回 data/config。
// 面板打开期间页面顶部一直显示“当前为覆盖结果”（OverrideBanner）。
import type { ReactNode } from "react";
import { TEXT } from "../i18n/zh";

export interface OverrideRow {
  readonly key: string;
  readonly value: string;
}

export interface OverrideState {
  readonly open: boolean;
  readonly rows: readonly OverrideRow[];
}

export const NO_OVERRIDES: OverrideState = { open: false, rows: [] };

/** 实际随请求发送的覆盖项：面板关闭时为空。 */
export function activeOverrides(s: OverrideState): readonly OverrideRow[] {
  return s.open ? s.rows.filter((r) => r.key.trim() !== "") : [];
}

export function OverrideBanner({ state }: { state: OverrideState }): ReactNode {
  if (!state.open) return null;
  return (
    <div className="override-banner" role="status" data-testid="override-banner">
      {TEXT.overrideBanner}
    </div>
  );
}

export interface OverridePanelProps {
  readonly state: OverrideState;
  readonly onChange: (next: OverrideState) => void;
  /** 可覆盖的参数引用串（GetCatalog kind = "param"）。 */
  readonly paramKeys: readonly string[];
}

export function OverridePanel({ state, onChange, paramKeys }: OverridePanelProps): ReactNode {
  const setRow = (i: number, row: OverrideRow): void => onChange({ ...state, rows: state.rows.map((r, j) => (j === i ? row : r)) });
  return (
    <section className="override-panel" aria-label={TEXT.overridePanel}>
      <button type="button" className="btn" onClick={() => onChange({ ...state, open: !state.open })}>
        {state.open ? TEXT.overrideClose : TEXT.overrideOpen}
      </button>
      {state.open && (
        <div className="override-rows">
          <datalist id="override-keys">
            {paramKeys.map((k) => (
              <option key={k} value={k} />
            ))}
          </datalist>
          {state.rows.map((r, i) => (
            <div className="override-row" key={i}>
              <input aria-label={TEXT.overrideKey} placeholder={TEXT.overrideKey} list="override-keys" value={r.key} onChange={(e) => setRow(i, { ...r, key: e.target.value })} />
              <input aria-label={TEXT.overrideValue} placeholder={TEXT.overrideValue} value={r.value} onChange={(e) => setRow(i, { ...r, value: e.target.value })} />
              <button type="button" className="btn" onClick={() => onChange({ ...state, rows: state.rows.filter((_, j) => j !== i) })}>
                {TEXT.overrideRemove}
              </button>
            </div>
          ))}
          <button type="button" className="btn" onClick={() => onChange({ ...state, rows: [...state.rows, { key: "", value: "" }] })}>
            {TEXT.overrideAdd}
          </button>
        </div>
      )}
    </section>
  );
}
