// 任务日志与详情的视图模型（P2-C08；04_ux/02 §4.6、§8；02_requirements/14 §3、§4）。
// 全是服务端下发的视图：状态、进度、奖励、红点、追踪上限都由服务端给，界面只分组与显示，不推进任务状态。
// 服务端任务视图合同（P2 合同任务）落地后由它映射到这里。
import type { ResourceId } from "../../../assets/manifest";

export const QUEST_SCREEN = { log: "UI-QUEST-001", detail: "UI-QUEST-002" } as const;

/** 同时追踪上限（服务端数据层 8 条，DEC-2026-156①；追踪标记由服务端定，客户端只显示）。 */
export const QUEST_TRACK_LIMIT = 8;

export const QUEST_TYPES = ["main", "side", "bounty", "trial", "weekly"] as const;
export type QuestType = (typeof QUEST_TYPES)[number];

/** 本阶段显示的页签：悬赏、试炼、周任务各页签本阶段隐藏（P2-C08）。 */
export const QUEST_TABS = ["main", "side"] as const satisfies readonly QuestType[];
export type QuestTab = (typeof QUEST_TABS)[number];

/** 日志里出现的状态（已接取之后的部分，02_requirements/14 §4）。 */
export type QuestState = "in_progress" | "submittable" | "settling" | "failed" | "frozen";

export interface QuestFactionView {
  readonly classId: string;
  readonly speakerNpcId: string;
  readonly textKey: string;
}

export interface QuestObjective {
  readonly objectiveId: string;
  readonly textKey: string;
  readonly current: number;
  readonly required: number;
  /** 目标进行中显示的系统提示或旁白文案键（P2-S07e hint_key）；空或缺省表示没有。 */
  readonly hintKey?: string;
  /** 门派视角目标的四门派各句（P2-B19 QuestObjective.faction_views），任务日志只读显示；普通目标不带。 */
  readonly factionViews?: readonly QuestFactionView[];
  /** 被前置目标锁住时，前置目标的文案键（P2-B21 目标前置，字段待后端定）；没锁为缺省。 */
  readonly lockedByKey?: string;
}

export interface QuestReward {
  readonly rewardId: string;
  readonly nameKey: string;
  readonly amount: number;
  /** 领取后是否角色绑定（服务端按奖励配置给出）。 */
  readonly bound: boolean;
  readonly iconId?: ResourceId;
}

export interface QuestEntry {
  readonly questId: string;
  readonly type: QuestType;
  readonly titleKey: string;
  readonly summaryKey: string;
  readonly state: QuestState;
  readonly objectives: readonly QuestObjective[];
  readonly rewards: readonly QuestReward[];
  /** 替代路径说明的文案键；没有为空。 */
  readonly altPathKey: string | null;
  readonly tracked: boolean;
  /** 服务端同步的红点（04_ux/02 §8：可提交任务）。 */
  readonly redDot: boolean;
  /** 玩家手动置顶（P2-C22，服务端 pinned）；缺省为否。 */
  readonly pinned?: boolean;
}

export interface QuestLogView {
  readonly entries: readonly QuestEntry[];
  /** 同时追踪上限（服务端读配置；02_requirements/14 §3 与 04_ux/02 §5.1 不一致，待裁决）。 */
  readonly trackLimit: number;
}

/** 当前这笔提交命令的状态（调用方按服务端结果给出）。 */
export type QuestSubmit =
  | { readonly state: "idle" | "pending" | "querying" | "success" }
  | { readonly state: "error"; readonly errorText: string };

export function entriesOf(entries: readonly QuestEntry[], type: QuestType): readonly QuestEntry[] {
  return entries.filter((q) => q.type === type);
}

/** 红点只在可提交任务上；看过后不再显示。已看集合由客户端本地按“任务 ID#状态”记（quest-seen.ts），状态变化后重新出现。 */
export function showsRedDot(entry: QuestEntry, seen: ReadonlySet<string>): boolean {
  return entry.redDot && entry.state === "submittable" && !seen.has(`${entry.questId}#${entry.state}`);
}

/** 只有支线能放弃（主线可暂停不可放弃，02_requirements/14 §3）；奖励结算中不能放弃。 */
export function canAbandon(entry: QuestEntry): boolean {
  return entry.type === "side" && entry.state !== "settling";
}
