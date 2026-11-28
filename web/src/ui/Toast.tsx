import type { ReactElement } from "react";
import { t } from "../i18n";
import { cssVars, type CssVarRef } from "./css-vars";
import "./shared.css";
import "./toast.css";

export type ToastKind = "pending" | "info" | "success" | "warn" | "error";

export interface ToastAction {
  readonly label: string;
  readonly onPress: () => void;
  /** 有原因即禁用并显示原因。 */
  readonly disabledReason?: string;
}

export interface ToastProps {
  readonly kind: ToastKind;
  readonly text: string;
  readonly action?: ToastAction;
}

// 每种提示：颜色 + 形状标识 + 类型文字，不只靠颜色。
const KIND_STYLE: Record<Exclude<ToastKind, "pending">, { color: CssVarRef; mark: CssVarRef }> = {
  info: { color: "var(--c-info)", mark: "var(--shape-circle)" },
  success: { color: "var(--c-success)", mark: "var(--shape-diamond)" },
  warn: { color: "var(--c-warn)", mark: "var(--shape-triangle)" },
  error: { color: "var(--c-danger)", mark: "var(--shape-triangle-down)" },
};

function kindLabel(kind: ToastKind): string {
  return kind === "pending" ? t("loc.ui.common.loading") : t(`loc.ui.toast.${kind}`);
}

export function Toast({ kind, text, action }: ToastProps): ReactElement {
  const urgent = kind === "error" || kind === "warn";
  const style = kind === "pending" ? undefined : cssVars({ "--toast-color": KIND_STYLE[kind].color });
  return (
    <div className="ui-toast" data-kind={kind} role={urgent ? "alert" : "status"} style={style}>
      {kind === "pending" ? (
        <span className="ui-spinner" data-mark="pending" aria-hidden="true" />
      ) : (
        <span
          className="ui-toast__mark"
          data-mark={kind}
          style={cssVars({ "--mark-shape": KIND_STYLE[kind].mark })}
          aria-hidden="true"
        />
      )}
      <span className="ui-toast__kind">{kindLabel(kind)}</span>
      <span className="ui-toast__text">{text}</span>
      {action ? (
        <span className="ui-toast__action-wrap">
          <button
            type="button"
            className="ui-toast__action"
            aria-disabled={action.disabledReason !== undefined}
            title={action.disabledReason}
            onClick={action.disabledReason === undefined ? action.onPress : undefined}
          >
            {action.label}
          </button>
          {action.disabledReason !== undefined ? <span className="ui-toast__reason">{action.disabledReason}</span> : null}
        </span>
      ) : null}
    </div>
  );
}

interface ToastRegionProps {
  readonly toasts: readonly (ToastProps & { readonly id: string })[];
}

/** 提示区：没有提示时只保留一个空的播报区域。 */
export function ToastRegion({ toasts }: ToastRegionProps): ReactElement {
  return (
    <div className="ui-toast-region" aria-live="polite" data-empty={toasts.length === 0}>
      {toasts.map(({ id, ...p }) => (
        <Toast key={id} {...p} />
      ))}
    </div>
  );
}
