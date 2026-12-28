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

type Objective = QuestTrack["objectives"][number];

/**
 * 被锁目标的“先完成谁”（P2-B21）：服务端给 locked 与前置目标 ID，客户端按 ID 在同一任务里查前置的文案键——
 * 取第一个未完成的前置；前置都完成了（锁还没刷新）取最后一个；查不到前置为空串（只显示锁，不显示名字）。没锁为缺省。
 */
function lockedByKeyOf(o: Objective, all: readonly Objective[]): string | undefined {
  if (!o.locked) return undefined;
  const prereqs = o.prerequisiteObjectiveIds.map((id) => all.find((x) => x.objectiveId === id)).filter((x): x is Objective => x !== undefined);
  return (prereqs.find((x) => !x.done) ?? prereqs[prereqs.length - 1])?.descKey ?? "";
}

const objectiveOf = (o: Objective, all: readonly Objective[]): QuestObjective => {
  const lockedByKey = lockedByKeyOf(o, all);
  const views = o.factionViews.map((v) => ({ classId: v.classId, speakerNpcId: v.speakerNpcId, textKey: v.textKey }));
  const base = { objectiveId: o.objectiveId, textKey: o.descKey, current: Number(o.current), required: Number(o.required), hintKey: o.hintKey, ...(views.length === 0 ? {} : { factionViews: views }) };
  return lockedByKey === undefined ? base : { ...base, lockedByKey };
};

function entryOf(q: QuestTrack): QuestEntry | null {
  const state = STATES.get(q.state);
  if (state === undefined) return null;
  return {
    questId: q.questId,
    type: typeOf(q.kind),
    titleKey: q.titleKey,
    summaryKey: "",
    state,
    objectives: q.objectives.map((o) => objectiveOf(o, q.objectives)),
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
  // 第一个未完成且没被前置锁住的目标；全被锁时取第一个未完成的（带锁显示），都完成了取最后一个（P2-B21）。
  const o = q.objectives.find((x) => !x.done && !x.locked) ?? q.objectives.find((x) => !x.done) ?? q.objectives[q.objectives.length - 1];
  const lockedByKey = o === undefined ? undefined : lockedByKeyOf(o, q.objectives);
  return {
    ...(lockedByKey === undefined ? {} : { lockedByKey }),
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

/** 进行中与可交付任务的目标文案键，键为“任务 ID:目标 ID”；地图任务标记据此写目标名字。 */
export function objectiveKeysOf(quests: readonly QuestTrack[]): ReadonlyMap<string, string> {
  const live = quests.filter((q) => q.state === QuestState.ACTIVE || q.state === QuestState.COMPLETABLE);
  return new Map(live.flatMap((q) => q.objectives.map((o): [string, string] => [`${q.questId}:${o.objectiveId}`, o.descKey])));
}

/** 几种视图一起给：世界页按需取，同一份任务数组只算一次。 */
export interface QuestLive {
  readonly log: QuestLogView;
  /** 地图任务标记的目标名字（objectiveKeysOf）。 */
  readonly objectiveKeys: ReadonlyMap<string, string>;
  readonly tracker: HudQuestTracker;
  /** 当前手动置顶顺序（P2-C22，置顶按钮据此整份替换）。 */
  readonly pins: readonly string[];
}

const EMPTY: QuestLive = { log: questLogOf([]), objectiveKeys: new Map(), tracker: hudTrackerOf([]), pins: [] };

/** 按任务数组引用缓存：世界状态每 tick 换新 self 对象，任务没变就返回同一个对象，useSyncExternalStore 不会引起重绘。 */
export function questLiveReader(readSelf: () => { readonly quests: readonly QuestTrack[] } | null): () => QuestLive {
  let lastQuests: readonly QuestTrack[] | null = null;
  let last = EMPTY;
  return () => {
    const self = readSelf();
    if (self === null) return EMPTY;
    if (self.quests !== lastQuests) {
      lastQuests = self.quests;
      last = { log: questLogOf(self.quests), objectiveKeys: objectiveKeysOf(self.quests), tracker: hudTrackerOf(self.quests), pins: pinnedIds(self.quests) };
    }
    return last;
  };
}
