import type { ReactElement, ReactNode } from "react";
import { t } from "../i18n";
import { PanelCorners } from "./PanelCorners";
import { StateView } from "./StateView";
import { HelpTip } from "./WindowParts";
import type { ViewState } from "./types";
import "./panel.css";

export type PanelProps = ViewState & {
  readonly title: string;
  readonly onClose?: () => void;
  readonly children?: ReactNode;
  /** 说明文字（窗口通用规格 4）：放进标题旁的“?”悬停提示，不占正文。 */
  readonly help?: string;
};

// 系统面板外框：标题、关闭、五种状态的内容区。打开面板不暂停世界（04_ux/02 §2）。
export function Panel(props: PanelProps): ReactElement {
  const { title, onClose, children, help } = props;
  return (
    <section className="ui-panel" data-state={props.view} aria-label={title}>
      <header className="ui-panel__header">
        <h2 className="ui-panel__title">{title}</h2>
        {help === undefined ? null : <HelpTip text={help} />}
        {onClose ? (
          <button type="button" className="ui-panel__close" aria-label={t("loc.ui.common.close")} onClick={onClose}>
            <span className="ui-panel__close-mark" aria-hidden="true" />
          </button>
        ) : null}
      </header>
      <div className="ui-panel__body">
        <StateView state={props}>{children}</StateView>
      </div>
      <PanelCorners />
    </section>
  );
}
