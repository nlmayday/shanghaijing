import type { ReactElement } from "react";
import { lookupCopy, t } from "../i18n";
import type { ConnectionState, ConnectionStatus } from "../net/connection";
import { cssVars, type CssVarRef } from "./css-vars";
import "./shared.css";
import "./connection.css";

interface ConnectionIndicatorProps {
  readonly state: Pick<ConnectionState, "status" | "attempt" | "copyKey">;
  readonly onRetry: () => void;
}

const LOOK: Record<ConnectionStatus, { color: CssVarRef; mark: CssVarRef | "spinner" }> = {
  idle: { color: "var(--c-text-dim)", mark: "var(--shape-square)" },
  connecting: { color: "var(--c-info)", mark: "spinner" },
  handshaking: { color: "var(--c-info)", mark: "spinner" },
  online: { color: "var(--c-success)", mark: "var(--shape-circle)" },
  reconnecting: { color: "var(--c-warn)", mark: "spinner" },
  "gave-up": { color: "var(--c-danger)", mark: "var(--shape-triangle-down)" },
  "upgrade-required": { color: "var(--c-danger)", mark: "var(--shape-triangle)" },
  "session-lost": { color: "var(--c-danger)", mark: "var(--shape-triangle)" },
  closed: { color: "var(--c-text-dim)", mark: "var(--shape-square)" },
};

function label(state: ConnectionIndicatorProps["state"]): string {
  switch (state.status) {
    case "reconnecting":
      return t("loc.ui.net.reconnecting", { attempt: state.attempt });
    case "gave-up":
      return t("loc.ui.net.gave_up");
    case "upgrade-required":
      return t("loc.ui.net.upgrade_required");
    case "session-lost":
      return t("loc.ui.net.session_lost");
    default:
      return t(`loc.ui.net.${state.status}`);
  }
}

// 连接状态指示：P0 只是显示部分的样张，UI-HUD-009 的完整实现（延迟、退出、断线滞留）在 P1。
export function ConnectionIndicator({ state, onRetry }: ConnectionIndicatorProps): ReactElement {
  const look = LOOK[state.status];
  const detail = (state.status === "upgrade-required" || state.status === "session-lost") && state.copyKey ? lookupCopy(state.copyKey) : null;
  return (
    <div className="ui-conn" data-connection={state.status} role="status" style={cssVars({ "--conn-color": look.color })}>
      {look.mark === "spinner" ? (
        <span className="ui-spinner ui-conn__spinner" data-mark="spinner" aria-hidden="true" />
      ) : (
        <span className="ui-conn__mark" data-mark="shape" style={cssVars({ "--mark-shape": look.mark })} aria-hidden="true" />
      )}
      <span className="ui-conn__label">{label(state)}</span>
      {detail !== null ? <span className="ui-conn__detail">{detail}</span> : null}
      {state.status === "gave-up" ? (
        <button type="button" className="ui-conn__retry" onClick={onRetry}>
          {t("loc.ui.common.retry")}
        </button>
      ) : null}
    </div>
  );
}
