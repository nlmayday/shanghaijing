// NPC 任务对白（P2-C08）：在 NPC 窗口里逐屏显示接取或交付对白，最后一屏给“接受任务 / 交付任务”按钮。
// 只报意图（onConfirm），命令由调用方发；按钮状态（处理中、错误原因）由调用方按命令表给出。
import { useEffect, useState, type ReactElement } from "react";
import { tn } from "../../../i18n/npc-menu";
import { Button } from "../../../ui";
import type { ButtonStateProps } from "../../../state/asset/control";
import type { NpcQuestAction } from "./npc-quest-model";

export interface NpcQuestTalkProps {
  /** 已取好文案的各屏（说话人名与正文）。 */
  readonly lines: readonly { readonly speaker: string; readonly text: string; readonly tag?: string }[];
  readonly action: NpcQuestAction;
  readonly button: ButtonStateProps;
  readonly onConfirm: () => void;
  readonly onBack: () => void;
  /** choose：最后一屏的选项（已取好文案）与选择回调。 */
  readonly options?: readonly { readonly optionId: string; readonly label: string }[];
  readonly onChoose?: (optionId: string) => void;
  /** 某一屏出现（埋点 dialogue.line.presented 用），参数是屏的下标；同一屏只报一次。 */
  readonly onLinePresented?: (index: number) => void;
}

export function NpcQuestTalk({ lines, action, button, onConfirm, onBack, options = [], onChoose, onLinePresented }: NpcQuestTalkProps): ReactElement {
  const [index, setIndex] = useState(0);
  const hasLine = lines[index] !== undefined;
  useEffect(() => {
    if (hasLine) onLinePresented?.(index);
    // 只按屏的下标报：回调换了引用不重报同一屏。
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [index, hasLine]);
  const line = lines[index];
  const last = index >= lines.length - 1;
  return (
    <div className="npc-talk" data-testid="npc-quest-talk">
      {line === undefined ? null : (
        <>
          {/* 门派视角屏以传讯形式出现（P2-B19）：说话人上方写“某门派传讯”。 */}
          {line.tag === undefined ? null : (
            <p className="npc-talk__tag" data-testid="npc-talk-tag">
              {line.tag}
            </p>
          )}
          <p className="npc-talk__speaker">{line.speaker}</p>
          <p className="npc-talk__text">{line.text}</p>
        </>
      )}
      {/* 对白选项：竖排整行（同类 PC MMO 的对话选项样式），一行一个，长句不挤成窄按钮。 */}
      {last && action === "choose" ? (
        <div className="npc-talk__options">
          {options.map((o) => (
            <Button key={`opt-${o.optionId}`} label={o.label} size="small" {...button} onPress={() => onChoose?.(o.optionId)} />
          ))}
        </div>
      ) : null}
      <div className="npc-talk__actions">
        <Button label={tn("loc.ui.npc.quest.back")} state="idle" variant="secondary" size="small" onPress={onBack} />
        {last && action === "choose" ? null : last ? (
          <Button key="confirm" label={tn(action === "submit" ? "loc.ui.npc.quest.submit" : "loc.ui.npc.quest.accept")} size="small" {...button} onPress={onConfirm} />
        ) : (
          <Button key={`next-${index}`} label={tn("loc.ui.npc.quest.next")} state="idle" size="small" onPress={() => setIndex(index + 1)} />
        )}
      </div>
    </div>
  );
}
