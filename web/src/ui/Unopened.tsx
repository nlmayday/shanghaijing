import type { ReactElement } from "react";
import { t } from "../i18n";
import "./unopened.css";

export interface UnopenedProps {
  /** 这里没开放的是什么、什么时候开放；不给用通用说法“该功能将在后续版本开放”。 */
  readonly text?: string;
  readonly testId?: string;
}

/**
 * 未开放（WINDOW_SPEC 第 17 节，总指挥 2026-12-25）：本阶段不做的功能，入口照样显示，
 * 用一个“未开放”小标加一行说明代替占位输入框或空窗口。小标文案全游戏一个键。
 */
export function Unopened({ text, testId }: UnopenedProps): ReactElement {
  return (
    <p className="ui-unopened" data-testid={testId}>
      <span className="ui-unopened__tag">{t("loc.ui.common.unopened.tag")}</span>
      <span className="ui-unopened__text">{text ?? t("loc.ui.common.unopened.text")}</span>
    </p>
  );
}
