// 接到 NPC 交互的服务菜单窗口（P2-C14）：按交互状态显示加载、菜单或错误；整理服务端菜单（npc-menu-model.ts），
// 文案取 NPC 文案表与错误码文案。单独懒加载成面板分包。
import type { ReactElement } from "react";
import type { ErrorCode } from "../../../gen/shj/v1/errors_pb";
import type { NpcServiceMenu, NpcServiceType } from "../../../gen/shj/v1/world_npc_pb";
import { lookupCopy } from "../../../i18n";
import { errorCopyKey } from "../../../i18n/errors";
import { npcName } from "../../../i18n/npc";
import { tn } from "../../../i18n/npc-menu";
import { npcMenuShown, type NpcPhase } from "../../../world/npc/npc-interaction";
import { menuRows, rowViews, type NpcMenuRow } from "./npc-menu-model";
import { NpcMenuWindow, type NpcMenuWindowProps } from "./NpcMenuWindow";

export interface ConnectedNpcMenuProps {
  readonly phase: NpcPhase;
  /** 当前 NPC 的 npc_id（标题用；菜单到了以菜单里的为准）。 */
  readonly npcId: string;
  readonly supports: (type: NpcServiceType) => boolean;
  readonly onChoose: (row: NpcMenuRow, menu: NpcServiceMenu) => void;
  readonly onRetry: () => void;
  readonly onClose: () => void;
  readonly initial: NpcMenuWindowProps["initial"];
}

const errorText = (code: ErrorCode): string => lookupCopy(errorCopyKey(code));

export default function ConnectedNpcMenu({ phase, npcId, supports, onChoose, onRetry, onClose, initial }: ConnectedNpcMenuProps): ReactElement | null {
  if (!npcMenuShown(phase)) return null;
  const common = { initial, onClose, onChoose: () => undefined, rows: [] } as const;
  if (phase.kind === "error") return <NpcMenuWindow {...common} title={npcName(npcId)} phase="error" errorText={errorText(phase.code)} onRetry={onRetry} />;
  if (phase.kind !== "menu") return <NpcMenuWindow {...common} title={npcName(npcId)} phase="loading" />;
  const { menu } = phase;
  const rows = menuRows(menu, supports);
  const choose = (serviceId: string): void => {
    const row = rows.find((r) => r.serviceId === serviceId);
    if (row !== undefined) onChoose(row, menu);
  };
  const views = rowViews(rows, { errorText, soonText: tn("loc.ui.npc.soon") });
  return <NpcMenuWindow {...common} title={npcName(menu.npcId)} phase="ready" rows={views} onChoose={choose} />;
}
