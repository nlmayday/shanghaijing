// NPC 菜单里的任务（P2-C08）：服务端菜单的 quests → 显示行与对白屏。只按服务端给的状态、门槛和对白显示，
// 能不能接、能不能交由服务端在命令里判定（节点门槛只用来提前提示，P2-S07e）。
import { QuestKind, QuestState, type DialogueView } from "../../../gen/shj/v1/world_progress_pb";
import type { NpcServiceMenu } from "../../../gen/shj/v1/world_npc_pb";

export type NpcQuestAction = "accept" | "submit";

export interface TalkLine {
  readonly speakerNpcId: string;
  readonly textKey: string;
}

export interface NpcQuestRow {
  readonly questId: string;
  readonly action: NpcQuestAction;
  readonly titleKey: string;
  readonly lines: readonly TalkLine[];
  /** 服务端给的境界节点门槛（0 或 1 表示没有）。 */
  readonly requiredNode: number;
  /** 角色节点已知且低于门槛：提前提示，不可点。 */
  readonly locked: boolean;
}

/** 单次连续对话不超过 4 屏（02_requirements/14 §13）。 */
const MAX_LINES = 4;

type ViewLike = Pick<DialogueView, "dialogueId"> & { readonly lines: readonly (TalkLine & { readonly dialogueId: string; readonly nextDialogueId: string; readonly options: readonly unknown[] })[] };

/** 从起始屏沿 next_dialogue_id 展开；遇到环、缺屏或带选项的屏就停。 */
export function talkLines(view: ViewLike | undefined): readonly TalkLine[] {
  if (view === undefined || view.lines.length === 0) return [];
  const byId = new Map(view.lines.map((l) => [l.dialogueId, l]));
  const out: TalkLine[] = [];
  const seen = new Set<string>();
  let cur = view.dialogueId === "" ? view.lines[0] : byId.get(view.dialogueId);
  while (cur !== undefined && !seen.has(cur.dialogueId) && out.length < MAX_LINES) {
    seen.add(cur.dialogueId);
    out.push({ speakerNpcId: cur.speakerNpcId, textKey: cur.textKey });
    if (cur.options.length > 0 || cur.nextDialogueId === "") break;
    cur = byId.get(cur.nextDialogueId);
  }
  return out;
}

const rank = (r: NpcQuestRow, kind: QuestKind): number => (r.action === "submit" ? 0 : 2) + (kind === QuestKind.MAIN ? 0 : 1);

/** 可交付在前，主线在支线前；不是可接或可交付的不显示。 */
export function questRows(menu: NpcServiceMenu, selfNode: number | null): readonly NpcQuestRow[] {
  const rows: { row: NpcQuestRow; order: number }[] = [];
  menu.quests.forEach((q, i) => {
    if (q.state !== QuestState.AVAILABLE && q.state !== QuestState.COMPLETABLE) return;
    const action: NpcQuestAction = q.state === QuestState.COMPLETABLE ? "submit" : "accept";
    const locked = action === "accept" && q.requiredNode > 1 && selfNode !== null && selfNode < q.requiredNode;
    const row: NpcQuestRow = { questId: q.questId, action, titleKey: q.titleKey, lines: talkLines(q.dialogue), requiredNode: q.requiredNode, locked };
    rows.push({ row, order: rank(row, q.kind) * 1000 + i });
  });
  return rows.sort((a, b) => a.order - b.order).map((r) => r.row);
}
