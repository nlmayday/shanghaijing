// NPC 任务行 → 显示（P2-C08）：任务名、行尾状态标签、锁住时的原因。文案取 NPC 菜单文案表。
import { tn } from "../../../i18n/npc-menu";
import type { NpcQuestAction, NpcQuestRow } from "./npc-quest-model";

export interface NpcQuestRowView {
  readonly questId: string;
  readonly label: string;
  readonly action: NpcQuestAction;
  /** 行尾短标签：可接、可交付、需达到第 N 节点。 */
  readonly tag: string;
  readonly locked: boolean;
  /** 锁住的完整原因（悬停提示）；没锁为空串。 */
  readonly reason: string;
}

const TAG = { accept: "loc.ui.npc.quest.tag.accept", submit: "loc.ui.npc.quest.tag.submit", choose: "loc.ui.npc.quest.tag.choose" } as const;

export function questRowViews(rows: readonly NpcQuestRow[], resolve: (key: string) => string): readonly NpcQuestRowView[] {
  return rows.map((r) => {
    const node = { node: r.requiredNode };
    const tag = r.locked ? tn("loc.ui.npc.quest.locked.tag", node) : tn(TAG[r.action]);
    return { questId: r.questId, label: resolve(r.titleKey), action: r.action, tag, locked: r.locked, reason: r.locked ? tn("loc.ui.npc.quest.locked.text", node) : "" };
  });
}
