// 帮助：重看可跳过的教学（P2-C09；02_requirements/14 §7.3；04_ux/01 §8“可否跳过及如何重看”）。
// 放在设置页的帮助一栏；设置页（P2-C11）做出来之前先作为独立组件进样张，不接 HUD 设置按钮。
// 列表与每条的状态由服务端给；点“重看”只报告意图，服务端重新下发那条教学的步骤。
import type { ReactElement } from "react";
import { tt, tutorialText } from "../../../i18n/tutorial";
import { Button, Panel, type ViewState } from "../../../ui";
import type { TutorialHelpEntry } from "./tutorial-model";
import "./tutorial.css";

export type TutorialHelpProps = ViewState & {
  readonly entries: readonly TutorialHelpEntry[];
  readonly resolve?: (key: string) => string;
  /** 已发出重看请求、等服务端下发的那一条。 */
  readonly replayingId?: string | null;
  readonly onReplay: (flowId: string) => void;
};

interface RowProps {
  readonly entry: TutorialHelpEntry;
  readonly resolve: (key: string) => string;
  readonly pending: boolean;
  readonly onReplay: (flowId: string) => void;
}

function Row({ entry, resolve, pending, onReplay }: RowProps): ReactElement {
  const label = tt("loc.ui.tutorial.help.replay");
  const press = (): void => onReplay(entry.flowId);
  const locked = entry.state === "locked";
  return (
    <li className="tutorial-help__row" data-testid={`tutorial-help-${entry.flowId}`} data-state={entry.state}>
      <div className="tutorial-help__text">
        <span className="tutorial-help__name">{resolve(entry.titleKey)}</span>
        <span className="tutorial-help__desc">{resolve(entry.descKey)}</span>
      </div>
      <span className="tutorial-help__state">{tt(`loc.ui.tutorial.help.state.${entry.state}`)}</span>
      {locked ? (
        <Button label={label} variant="secondary" state="disabled" disabledReason={entry.lockedReasonKey !== undefined ? resolve(entry.lockedReasonKey) : tt("loc.ui.tutorial.help.state.locked")} onPress={press} />
      ) : (
        <Button label={label} variant="secondary" state={pending ? "pending" : "idle"} onPress={press} />
      )}
    </li>
  );
}

export function TutorialHelp(props: TutorialHelpProps): ReactElement {
  const { entries, resolve = tutorialText, replayingId = null, onReplay } = props;
  const title = tt("loc.ui.tutorial.help.title");
  if (props.view === "ready" && entries.length === 0) return <Panel title={title} view="empty" emptyText={tt("loc.ui.tutorial.help.empty")} />;
  return (
    <div className="tutorial-help">
      <Panel {...props} title={title}>
        <ul className="tutorial-help__list" aria-label={tt("loc.ui.tutorial.help.list")}>
          {entries.map((e) => (
            <Row key={e.flowId} entry={e} resolve={resolve} pending={replayingId === e.flowId} onReplay={onReplay} />
          ))}
        </ul>
      </Panel>
    </div>
  );
}
