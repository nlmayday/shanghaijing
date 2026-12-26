// 任务追踪导航（C.md P2 任务条“点追踪条目后寻路到目标的合法交互距离；连续重算失败时停止并提示”）：
// 点追踪条目，沿点地移动的同一条路走向第一个未完成目标的位置（服务端下发的 QuestObjective.target_position，P2-S07f）。
// 走到即结束；走不过去、路上停下、没有目标位置或目标在别的地图时停止，追踪栏显示“已停止”与提示。
// 寻路途中的重算由移动控制器负责（连续重算失败才报走路失败），这里只看走路结果。
// 埋点 navigation.route.result（target、result、recalc_count、deviation_s）：deviation_s 按总指挥 2026-12-26 临时口径，
// 导航中玩家手动打断、并走离路线的累计秒数——手动移动打断时暂停这次导航，再点同一条目接着走，中间的时间计入；
// 到达、失败时报；去导航别的任务或会话结束时，没走完的那次报 interrupted。重算次数是移动控制器每段走路报来的次数之和。
import { QuestState, type QuestTrack } from "../gen/shj/v1/world_progress_pb";
import type { PositionMm } from "../state/world/types";
import { approachPoint } from "./npc/npc-interaction";

export interface QuestNavState {
  readonly navigatingId: string | null;
  readonly failed: boolean;
  /** 目标全部完成（可提交）、没有寻路目标：追踪栏提示回去找交付人，不报寻路失败。 */
  readonly completed?: true;
}

export interface QuestNavDeps {
  readonly walkTo: (target: PositionMm) => boolean;
  readonly quests: () => readonly QuestTrack[];
  readonly mapId: () => string;
  /** 自己此刻的位置；给了才能寻路到交付人（停在 stopShortMm 外，与点 NPC 一致）。 */
  readonly selfPosition?: () => PositionMm | null;
  readonly stopShortMm?: number;
  /** 毫秒时钟（偏离计时）；与 onResult 一起给。 */
  readonly now?: () => number;
  /** 一次导航结束（埋点 navigation.route.result）。 */
  readonly onResult?: (r: NavResult) => void;
}

export interface NavResult {
  readonly target: string;
  readonly result: "arrived" | "failed" | "interrupted";
  readonly recalc_count: number;
  readonly deviation_s: number;
}

/** 一次导航（从点条目到到达、失败或被别的导航顶掉）。 */
interface Trip {
  readonly questId: string;
  recalc: number;
  deviationMs: number;
  pausedAt: number | null;
}

export interface QuestNav {
  get(): QuestNavState;
  subscribe(listener: () => void): () => void;
  navigate(questId: string): void;
  /** 一段走路结束：到达、走不过去、被手动移动打断；replans 是这段走路里的重算次数。 */
  walkEnded(reason: "arrived" | "failed" | "interrupted", replans?: number): void;
  /** 会话结束：没走完的导航报 interrupted。 */
  dispose(): void;
}

const IDLE: QuestNavState = { navigatingId: null, failed: false };

/** 第一个未完成、在当前地图上有目标位置的目标位置；没有为 null。 */
function targetOf(quest: QuestTrack | undefined, mapId: string): PositionMm | null {
  const o = quest?.objectives.find((x) => !x.done && x.targetPosition !== undefined && x.targetMapId === mapId);
  return o?.targetPosition === undefined ? null : { xMm: o.targetPosition.xMm, yMm: o.targetPosition.yMm };
}

/** 交付人在当前地图上的站位（服务端 QuestTrack.submit_*，后端 04f7fbfa）；没有或在别的图为 null。 */
function submitOf(quest: QuestTrack | undefined, mapId: string): PositionMm | null {
  const p = quest?.submitPosition;
  return p === undefined || quest?.submitMapId !== mapId ? null : { xMm: p.xMm, yMm: p.yMm };
}

export function createQuestNav(deps: QuestNavDeps): QuestNav {
  let state = IDLE;
  const now = deps.now ?? (() => 0);
  let trip: Trip | null = null;
  const close = (result: NavResult["result"]): void => {
    if (trip === null) return;
    const t = trip;
    trip = null;
    const deviationMs = t.deviationMs + (t.pausedAt === null ? 0 : now() - t.pausedAt);
    deps.onResult?.({ target: t.questId, result, recalc_count: t.recalc, deviation_s: deviationMs / 1000 });
  };
  /** 开始或接着一次导航：换了任务先把上一次报 interrupted；同一任务从暂停接着走，暂停的时间计入偏离。 */
  const begin = (questId: string): void => {
    if (trip !== null && trip.questId !== questId) close("interrupted");
    if (trip === null) {
      trip = { questId, recalc: 0, deviationMs: 0, pausedAt: null };
      return;
    }
    if (trip.pausedAt !== null) {
      trip.deviationMs += now() - trip.pausedAt;
      trip.pausedAt = null;
    }
  };
  const listeners = new Set<() => void>();
  const set = (next: QuestNavState): void => {
    state = next;
    listeners.forEach((fn) => fn());
  };
  /** 可提交：走到交付人跟前；已在跟前什么都不做；交付人不在本图（或不知道自己位置）时提示回去找交付人。 */
  const navigateToSubmit = (questId: string, npc: PositionMm | null): void => {
    const self = deps.selfPosition?.() ?? null;
    if (npc === null || self === null || deps.stopShortMm === undefined) {
      set({ navigatingId: questId, failed: true, completed: true });
      close("failed");
      return;
    }
    const stop = approachPoint(self, npc, deps.stopShortMm);
    if (stop === null) {
      set(IDLE);
      close("arrived");
      return;
    }
    const ok = deps.walkTo(stop);
    set({ navigatingId: questId, failed: !ok });
    if (!ok) close("failed");
  };
  return {
    get: () => state,
    subscribe(listener) {
      listeners.add(listener);
      return () => listeners.delete(listener);
    },
    navigate(questId) {
      begin(questId);
      const quest = deps.quests().find((q) => q.questId === questId);
      const target = targetOf(quest, deps.mapId());
      if (target === null && quest?.state === QuestState.COMPLETABLE) {
        navigateToSubmit(questId, submitOf(quest, deps.mapId()));
        return;
      }
      const ok = target !== null && deps.walkTo(target);
      set({ navigatingId: questId, failed: !ok });
      if (!ok) close("failed");
    },
    walkEnded(reason, replans = 0) {
      if (state.navigatingId === null || state.failed) return;
      if (trip !== null) trip.recalc += replans;
      if (reason === "interrupted") {
        if (trip !== null) trip.pausedAt = now();
        set(IDLE);
        return;
      }
      set(reason === "arrived" ? IDLE : { navigatingId: state.navigatingId, failed: true });
      close(reason);
    },
    dispose() {
      close("interrupted");
    },
  };
}
