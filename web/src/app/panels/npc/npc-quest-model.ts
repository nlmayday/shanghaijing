// NPC 菜单里的任务（P2-C08）：服务端菜单的 quests → 显示行与对白屏。只按服务端给的状态、门槛和对白显示，
// 能不能接、能不能交由服务端在命令里判定（节点门槛只用来提前提示，P2-S07e）。
import { QuestKind, QuestState, type DialogueView } from "../../../gen/shj/v1/world_progress_pb";
import type { NpcServiceMenu } from "../../../gen/shj/v1/world_npc_pb";

/** accept 可接、submit 可交付、choose 进行中且在等本 NPC 的对白选择（P2-S07f）。 */
export type NpcQuestAction = "accept" | "submit" | "choose";

export interface TalkChoice {
  readonly dialogueId: string;
  readonly options: readonly { readonly optionId: string; readonly textKey: string }[];
}

export interface TalkLine {
  readonly speakerNpcId: string;
  readonly textKey: string;
  /** 门派视角屏（P2-B19 DialogueLine.faction_class_id）：本人门派；普通屏为空串。 */
  readonly factionClassId: string;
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
  /** choose 行：对白最后一屏的选项；其余为 null。 */
  readonly choice: TalkChoice | null;
}

/** 单次连续对话不超过 4 屏（02_requirements/14 §13）。 */
const MAX_LINES = 4;

type ViewLine = Omit<TalkLine, "factionClassId"> & { readonly factionClassId?: string } & { readonly dialogueId: string; readonly nextDialogueId: string; readonly options: readonly { readonly optionId: string; readonly textKey: string }[] };
type ViewLike = Pick<DialogueView, "dialogueId"> & { readonly lines: readonly ViewLine[] };

/** 从起始屏沿 next_dialogue_id 展开的各屏；遇到环、缺屏或带选项的屏就停（带选项的屏是最后一屏）。 */
function walk(view: ViewLike | undefined): readonly ViewLine[] {
  if (view === undefined || view.lines.length === 0) return [];
  const byId = new Map(view.lines.map((l) => [l.dialogueId, l]));
  const out: ViewLine[] = [];
  const seen = new Set<string>();
  let cur = view.dialogueId === "" ? view.lines[0] : byId.get(view.dialogueId);
  while (cur !== undefined && !seen.has(cur.dialogueId) && out.length < MAX_LINES) {
    seen.add(cur.dialogueId);
    out.push(cur);
    if (cur.options.length > 0 || cur.nextDialogueId === "") break;
    cur = byId.get(cur.nextDialogueId);
  }
  return out;
}

export function talkLines(view: ViewLike | undefined): readonly TalkLine[] {
  return walk(view).map((l) => ({ speakerNpcId: l.speakerNpcId, textKey: l.textKey, factionClassId: l.factionClassId ?? "" }));
}

/** 展开后最后一屏的选项（对白选择）；没有选项为 null。 */
export function talkChoice(view: ViewLike | undefined): TalkChoice | null {
  const last = walk(view).at(-1);
  if (last === undefined || last.options.length === 0) return null;
  return { dialogueId: last.dialogueId, options: last.options.map((o) => ({ optionId: o.optionId, textKey: o.textKey })) };
}

const ACTION_RANK: Readonly<Record<NpcQuestAction, number>> = { submit: 0, choose: 2, accept: 4 };
const rank = (r: NpcQuestRow, kind: QuestKind): number => ACTION_RANK[r.action] + (kind === QuestKind.MAIN ? 0 : 1);

const actionOf = (state: QuestState): NpcQuestAction | null => {
  if (state === QuestState.COMPLETABLE) return "submit";
  if (state === QuestState.AVAILABLE) return "accept";
  return state === QuestState.ACTIVE ? "choose" : null;
};

/** 可交付、等选择、可接依次排，主线在支线前；其余状态不显示。 */
export function questRows(menu: NpcServiceMenu, selfNode: number | null): readonly NpcQuestRow[] {
  const rows: { row: NpcQuestRow; order: number }[] = [];
  menu.quests.forEach((q, i) => {
    const action = actionOf(q.state);
    if (action === null) return;
    const locked = action === "accept" && q.requiredNode > 1 && selfNode !== null && selfNode < q.requiredNode;
    const row: NpcQuestRow = { questId: q.questId, action, titleKey: q.titleKey, lines: talkLines(q.dialogue), requiredNode: q.requiredNode, locked, choice: action === "choose" ? talkChoice(q.dialogue) : null };
    rows.push({ row, order: rank(row, q.kind) * 1000 + i });
  });
  return rows.sort((a, b) => a.order - b.order).map((r) => r.row);
}
