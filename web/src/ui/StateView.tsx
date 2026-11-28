import type { ReactElement, ReactNode } from "react";
import { t } from "../i18n";
import type { ViewState } from "./types";
import "./shared.css";
import "./state-view.css";

interface StateViewProps {
  readonly state: ViewState;
  readonly children?: ReactNode;
}

// 加载、空、错误、禁用四种非正常状态的统一呈现；正常状态渲染 children。
export function StateView({ state, children }: StateViewProps): ReactElement {
  switch (state.view) {
    case "loading":
      return (
        <div className="ui-state ui-state--loading" role="status" aria-live="polite">
          <span className="ui-state__skeleton" aria-hidden="true" />
          <span className="ui-state__skeleton ui-state__skeleton--short" aria-hidden="true" />
          <span className="ui-state__text">{t("loc.ui.common.loading")}</span>
        </div>
      );
    case "empty":
      return (
        <div className="ui-state ui-state--empty">
          <span className="ui-state__text">{state.emptyText}</span>
          {state.nextStep}
        </div>
      );
    case "error":
      return (
        <div className="ui-state ui-state--error" role="alert">
          <span className="ui-state__text">{state.errorText}</span>
          {state.onRetry ? (
            <button type="button" className="ui-state__retry" onClick={state.onRetry}>
              {t("loc.ui.common.retry")}
            </button>
          ) : null}
        </div>
      );
    case "disabled":
      return (
        <div className="ui-state ui-state--disabled" aria-disabled="true">
          <span className="ui-state__text">{state.disabledReason}</span>
        </div>
      );
    case "ready":
      return <>{children}</>;
  }
}
