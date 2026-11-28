import type { ReactElement } from "react";
import { t } from "../i18n";
import type { ViewState } from "./types";
import "./progress.css";

export type ProgressBarProps = ViewState & {
  readonly label: string;
  readonly value?: number;
  readonly max?: number;
};

// 进度条：数值来自服务端快照；加载时为不定进度。
export function ProgressBar(props: ProgressBarProps): ReactElement {
  const { label, value = 0, max = 1 } = props;
  const ratio = max > 0 ? Math.min(1, Math.max(0, value / max)) : 0;
  const ready = props.view === "ready";
  const note =
    props.view === "empty"
      ? props.emptyText
      : props.view === "error"
        ? props.errorText
        : props.view === "disabled"
          ? props.disabledReason
          : props.view === "loading"
            ? t("loc.ui.common.loading")
            : null;
  return (
    <div className="ui-progress" data-state={props.view}>
      <div className="ui-progress__head">
        <span>{label}</span>
        {ready ? (
          <span className="ui-progress__value">
            {value} / {max}
          </span>
        ) : null}
      </div>
      <div
        className="ui-progress__track"
        role="progressbar"
        aria-label={label}
        aria-valuemin={0}
        aria-valuemax={ready ? max : undefined}
        aria-valuenow={ready ? value : undefined}
        aria-busy={props.view === "loading"}
      >
        <span className="ui-progress__fill" style={{ flexGrow: ready ? ratio : 0 }} />
        <span className="ui-progress__rest" style={{ flexGrow: ready ? 1 - ratio : 1 }} />
      </div>
      {note !== null ? (
        <span className="ui-progress__note" role={props.view === "error" ? "alert" : undefined}>
          {note}
        </span>
      ) : null}
    </div>
  );
}
