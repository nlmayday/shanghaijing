// 任务视图的映射（P2-C08，B13）：自己状态里的 QuestTrack 列表 → 任务窗口的日志视图与 HUD 追踪视图。
// 纯函数；不认识的状态不显示（不抛错），奖励、摘要、替代路径协议里没有，不造数据。
import { QuestKind, QuestState, type QuestTrack } from "../gen/shj/v1/world_progress_pb";
import type { HudQuestTrack, HudQuestTracker } from "../app/panels/hud/quest-tracker-types";
import { QUEST_TRACK_LIMIT, type QuestEntry, type QuestLogView, type QuestObjective, type QuestState as EntryState, type QuestType } from "../app/panels/quest/quest-model";

const STATES: ReadonlyMap<QuestState, EntryState> = new Map([
  [QuestState.ACTIVE, "in_progress"],
  [QuestState.COMPLETABLE, "submittable"],
  [QuestState.REWARDING, "settling"],
  [QuestState.FAILED, "failed"],
  [QuestState.MIGRATION_REQUIRED, "frozen"],
]);

/** 主线归主线；支线、新手引导与未标明的归支线页签。 */
function typeOf(kind: QuestKind): QuestType {
  return kind === QuestKind.MAIN ? "main" : "side";
}

const objectiveOf = (o: QuestTrack["objectives"][number]): QuestObjective => ({ objectiveId: o.objectiveId, textKey: o.descKey, current: Number(o.current), required: Number(o.required), hintKey: o.hintKey });

function entryOf(q: QuestTrack): QuestEntry | null {
  const state = STATES.get(q.state);
  if (state === undefined) return null;
  return {
    questId: q.questId,
    type: typeOf(q.kind),
    titleKey: q.titleKey,
    summaryKey: "",
    state,
    objectives: q.objectives.map(objectiveOf),
    rewards: [],
    altPathKey: null,
    tracked: q.tracked,
    pinned: q.pinned,
    redDot: state === "submittable",
  };
}

export function questLogOf(quests: readonly QuestTrack[]): QuestLogView {
  const entries: QuestEntry[] = [];
  for (const q of quests) {
    const e = entryOf(q);
    if (e !== null) entries.push(e);
  }
  return { entries, trackLimit: QUEST_TRACK_LIMIT };
}

function hudTrackOf(q: QuestTrack): HudQuestTrack {
  const o = q.objectives.find((x) => !x.done) ?? q.objectives[q.objectives.length - 1];
  return {
    questId: q.questId,
    titleKey: q.titleKey,
    objectiveKey: o?.descKey ?? "",
    current: o === undefined ? 0 : Number(o.current),
    required: o === undefined ? 0 : Number(o.required),
    submittable: q.state === QuestState.COMPLETABLE,
    hintKey: q.state === QuestState.COMPLETABLE || o === undefined || o.done ? "" : o.hintKey,
  };
}

export function hudTrackerOf(quests: readonly QuestTrack[]): HudQuestTracker {
  const entries = quests
    .filter((q) => q.tracked && STATES.has(q.state))
    .slice().sort((a, b) => a.trackOrder - b.trackOrder)
    .map(hudTrackOf);
  return { phase: "ready", entries, navigatingId: null, navigationFailed: false };
}

/** 当前手动置顶的任务 ID，按 track_order（置顶的排在最前，即玩家定的顺序，P2-C22）。 */
export function pinnedIds(quests: readonly QuestTrack[]): readonly string[] {
  return quests.filter((q) => q.pinned).slice().sort((a, b) => a.trackOrder - b.trackOrder).map((q) => q.questId);
}

/** 两种视图一起给：世界页按需取，同一份任务数组只算一次。 */
export interface QuestLive {
  readonly log: QuestLogView;
  readonly tracker: HudQuestTracker;
  /** 当前手动置顶顺序（P2-C22，置顶按钮据此整份替换）。 */
  readonly pins: readonly string[];
}

const EMPTY: QuestLive = { log: questLogOf([]), tracker: hudTrackerOf([]), pins: [] };

/** 按任务数组引用缓存：世界状态每 tick 换新 self 对象，任务没变就返回同一个对象，useSyncExternalStore 不会引起重绘。 */
export function questLiveReader(readSelf: () => { readonly quests: readonly QuestTrack[] } | null): () => QuestLive {
  let lastQuests: readonly QuestTrack[] | null = null;
  let last = EMPTY;
  return () => {
    const self = readSelf();
    if (self === null) return EMPTY;
    if (self.quests !== lastQuests) {
      lastQuests = self.quests;
      last = { log: questLogOf(self.quests), tracker: hudTrackerOf(self.quests), pins: pinnedIds(self.quests) };
    }
    return last;
  };
}
