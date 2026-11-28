import { useState, type ReactElement, type ReactNode } from "react";
import { StateView } from "./StateView";
import type { ViewState } from "./types";
import "./tabs.css";

export interface TabDef {
  readonly id: string;
  readonly label: string;
  /** 有原因即禁用；按下时在标签栏下方显示原因。 */
  readonly disabledReason?: string;
}

export type TabsProps = ViewState & {
  readonly tabs: readonly TabDef[];
  readonly activeId: string;
  readonly onChange: (id: string) => void;
  readonly children?: ReactNode;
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
    <div className="ui-tabs" data-state={props.view}>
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
          </button>
        ))}
      </div>
      {notice !== null ? <p className="ui-tabs__notice">{notice}</p> : null}
      <div className="ui-tabs__panel" role="tabpanel">
        <StateView state={props}>{children}</StateView>
      </div>
    </div>
  );
}
