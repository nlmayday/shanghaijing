// 接到资产会话的任务窗口（P2-C08，B13）：日志取世界状态的任务视图（调用方给 log）；放弃走 QUEST_ABANDON 资产命令，
// 等服务端结果，被拒（QUEST_NOT_ACTIVE、主线不可放弃等）在详情里写错误码文案。追踪标记由服务端定、没有追踪命令，
// 提交与接取协议未定，这里不接：提交按钮只在可提交任务上出现，按下不发命令。
import { useState, type ReactElement } from "react";
import { useAssetSnapshot, type AssetSession } from "../../../state/asset";
import { buttonStateOf, commandControl } from "../../../state/asset/control";
import { movePin, nextPins, questAbandonSpec, questPinSetSpec } from "../../../state/asset/quest-commands";
import type { QuestLogView } from "./quest-model";
import { QuestWindow, type QuestWindowProps } from "./QuestWindow";

export interface ConnectedQuestWindowProps {
  readonly session: AssetSession;
  readonly log: QuestLogView;
  /** 当前手动置顶顺序（P2-C22）；不给不出置顶按钮。 */
  readonly pins?: readonly string[];
  readonly initial: QuestWindowProps["initial"];
  readonly inline?: boolean;
  readonly onClose: () => void;
}

const noop = (): void => undefined;

export function ConnectedQuestWindow({ session, log, pins, initial, inline, onClose }: ConnectedQuestWindowProps): ReactElement {
  const snapshot = useAssetSnapshot(session);
  const [abandoned, setAbandoned] = useState<string | null>(null);
  const button = abandoned === null ? null : buttonStateOf(commandControl(snapshot, questAbandonSpec(abandoned)));
  const abandonError = button?.state === "error" ? button.errorText : undefined;
  const abandon = (questId: string): void => {
    setAbandoned(questId);
    void session.submit(questAbandonSpec(questId));
  };
  const pinButton = buttonStateOf(commandControl(snapshot, questPinSetSpec([])));
  const pin = (questId: string, on: boolean): void => {
    session.dismiss(questPinSetSpec([]).key);
    void session.submit(questPinSetSpec(nextPins(pins ?? [], questId, on)));
  };
  const move = (questId: string, dir: -1 | 1): void => {
    const next = movePin(pins ?? [], questId, dir);
    if (next === pins) return;
    session.dismiss(questPinSetSpec([]).key);
    void session.submit(questPinSetSpec(next));
  };
  const pinProps = pins === undefined ? {} : { onPin: pin, onMovePin: move, pinOrder: pins, pinPending: pinButton.state === "pending" || pinButton.state === "disabled", ...(pinButton.state === "error" ? { pinError: pinButton.errorText } : {}) };
  return (
    <QuestWindow
      {...pinProps}
      phase="ready"
      log={log}
      submit={{ state: "idle" }}
      bagFull={false}
      initial={initial}
      inline={inline ?? false}
      trackEditable={false}
      {...(abandonError === undefined ? {} : { abandonError })}
      onClose={onClose}
      onTrack={noop}
      onUntrack={noop}
      onSubmit={noop}
      onAbandon={abandon}
    />
  );
}
