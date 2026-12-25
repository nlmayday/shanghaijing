// 接到 NPC 交互的服务菜单窗口（P2-C14）：按交互状态显示加载、菜单或错误；整理服务端菜单（npc-menu-model.ts），
// 文案取 NPC 文案表与错误码文案。单独懒加载成面板分包。
import { useEffect, useState, type ReactElement } from "react";
import type { NpcServiceMenu, NpcServiceType } from "../../../gen/shj/v1/world_npc_pb";
import { lookupCopy } from "../../../i18n";
import { npcGreeting, npcName } from "../../../i18n/npc";
import { questAcceptSpec, questSubmitSpec } from "../../../state/asset/quest-commands";
import { useAssetCommand } from "../../../state/asset/react";
import type { AssetSession } from "../../../state/asset/session";
import { tn } from "../../../i18n/npc-menu";
import { npcMenuShown, type NpcPhase } from "../../../world/npc/npc-interaction";
import { npcBustId } from "./npc-art";
import { blockCopy, NPC_SOON, npcErrorText } from "./npc-menu-copy";
import { menuRows, rowViews, type NpcMenuRow } from "./npc-menu-model";
import { NpcMenuWindow, type NpcMenuWindowProps } from "./NpcMenuWindow";
import { questRows, type NpcQuestRow } from "./npc-quest-model";
import { questRowViews } from "./npc-quest-view";
import { NpcQuestTalk } from "./NpcQuestTalk";

export interface ConnectedNpcMenuProps {
  readonly phase: NpcPhase;
  /** 当前 NPC 的 npc_id（标题用；菜单到了以菜单里的为准）。 */
  readonly npcId: string;
  readonly supports: (type: NpcServiceType) => boolean;
  readonly onChoose: (row: NpcMenuRow, menu: NpcServiceMenu) => void;
  readonly onRetry: () => void;
  readonly onClose: () => void;
  readonly initial: NpcMenuWindowProps["initial"];
  /** 接取、交付任务用的资产会话（P2-C08）；没有时不列任务。 */
  readonly assets?: AssetSession | null;
  /** 角色当前境界节点（只用来提前提示门槛）；未知为 null。 */
  readonly selfNode?: number | null;
}

/** 接取或交付的对白与命令：命令成功就关窗（任务日志由服务端同步，下次打开菜单是新的）。 */
function QuestTalk({ session, row, npcEntityId, onBack, onDone }: { readonly session: AssetSession; readonly row: NpcQuestRow; readonly npcEntityId: bigint; readonly onBack: () => void; readonly onDone: () => void }): ReactElement {
  const [spec] = useState(() => (row.action === "submit" ? questSubmitSpec(row.questId, npcEntityId) : questAcceptSpec(row.questId, npcEntityId)));
  const command = useAssetCommand(session, spec);
  const { dismiss } = command;
  const succeeded = command.control.kind === "success";
  useEffect(() => {
    if (!succeeded) return;
    dismiss();
    onDone();
  }, [succeeded, dismiss, onDone]);
  const lines = row.lines.map((l) => ({ speaker: npcName(l.speakerNpcId), text: lookupCopy(l.textKey) }));
  const back = (): void => {
    dismiss();
    onBack();
  };
  return <NpcQuestTalk lines={lines} action={row.action} button={command.button} onConfirm={command.submit} onBack={back} />;
}

/** 招呼语：配置里有台词用台词，没有用通用一句。 */
const greetingOf = (npcId: string): string => npcGreeting(npcId) || tn("loc.ui.npc.greet");

export default function ConnectedNpcMenu({ phase, npcId, supports, onChoose, onRetry, onClose, initial, assets = null, selfNode = null }: ConnectedNpcMenuProps): ReactElement | null {
  const [picked, setPicked] = useState<string | null>(null);
  if (!npcMenuShown(phase)) return null;
  const common = { initial, onClose, onChoose: () => undefined, rows: [], greeting: greetingOf(npcId), bust: npcBustId(npcId) } as const;
  if (phase.kind === "error") return <NpcMenuWindow {...common} title={npcName(npcId)} phase="error" errorText={npcErrorText(phase.code)} onRetry={onRetry} />;
  if (phase.kind !== "menu") return <NpcMenuWindow {...common} title={npcName(npcId)} phase="loading" />;
  const { menu } = phase;
  const rows = menuRows(menu, supports);
  const choose = (serviceId: string): void => {
    const row = rows.find((r) => r.serviceId === serviceId);
    if (row !== undefined) onChoose(row, menu);
  };
  const views = rowViews(rows, { block: blockCopy, soon: NPC_SOON() });
  const quests = assets === null ? [] : questRows(menu, selfNode);
  const row = quests.find((q) => q.questId === picked);
  const talk = assets === null || row === undefined ? undefined : <QuestTalk session={assets} row={row} npcEntityId={menu.npcEntityId} onBack={() => setPicked(null)} onDone={onClose} />;
  return (
    <NpcMenuWindow
      {...common}
      title={npcName(menu.npcId)}
      greeting={greetingOf(menu.npcId)}
      bust={npcBustId(menu.npcId)}
      phase="ready"
      rows={views}
      onChoose={choose}
      quests={questRowViews(quests, lookupCopy)}
      onQuest={setPicked}
      {...(talk === undefined ? {} : { talk })}
    />
  );
}
