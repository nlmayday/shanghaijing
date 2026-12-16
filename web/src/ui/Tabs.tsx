import { useState, type ReactElement, type ReactNode } from "react";
import { StateView } from "./StateView";
import type { ViewState } from "./types";
import "./tabs.css";

export interface TabDef {
  readonly id: string;
  readonly label: string;
  /** 有原因即禁用；按下时在标签栏下方显示原因。 */
  readonly disabledReason?: string;
  /** 红点（04_ux/02 §8 允许的几类，如可提交任务）：由服务端同步的状态决定，看过即由调用方清除。 */
  readonly dot?: boolean;
}

export type TabsProps = ViewState & {
  readonly tabs: readonly TabDef[];
  readonly activeId: string;
  readonly onChange: (id: string) => void;
  readonly children?: ReactNode;
  /** 放在标签栏右侧的附加控件（如背包的搜索框），与标签同一行。 */
  readonly barExtra?: ReactNode;
  /** window：窗口通用规格的小页签（高 30、正文字号，不撑满整行）。 */
  readonly variant?: "window";
};

export function Tabs(props: TabsProps): ReactElement {
  const { tabs, activeId, onChange, children } = props;
  const [notice, setNotice] = useState<string | null>(null);
  const press = (tab: TabDef): void => {
    if (tab.disabledReason !== undefined) {
      setNotice(tab.disabledReason);
      return;
    }
    setNotice(null);
    if (tab.id !== activeId) onChange(tab.id);
  };
  return (
    <div className="ui-tabs" data-state={props.view} data-variant={props.variant}>
      <div className="ui-tabs__list" role="tablist">
        {tabs.map((tab) => (
          <button
            key={tab.id}
            type="button"
            role="tab"
            className="ui-tab"
            aria-selected={tab.id === activeId}
            aria-disabled={tab.disabledReason !== undefined}
            title={tab.disabledReason}
            onClick={() => press(tab)}
          >
            {tab.label}
            {tab.dot === true ? <span className="ui-red-dot" data-red-dot="" aria-hidden="true" /> : null}
          </button>
        ))}
        {props.barExtra !== undefined ? <div className="ui-tabs__extra">{props.barExtra}</div> : null}
      </div>
      {notice !== null ? <p className="ui-tabs__notice">{notice}</p> : null}
      <div className="ui-tabs__panel" role="tabpanel">
        <StateView state={props}>{children}</StateView>
      </div>
    </div>
  );
}
