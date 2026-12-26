// 任务交互的上行（P2-S07f）：InteractRequest 按信封请求 ID 收 InteractReceipt。只管按钮状态（处理中）与拒绝原因；
// 受理后任务进度照常由服务端的任务同步更新。结果未知或断线重连后不重发同一个请求 ID，玩家再按一次就是新请求。
// P2-A19 按顺序交互组：回执带 group 时照搬服务端给的本组进度（已按顺序完成的交互点、是否全组完成）；顺序错误重置时
// 本组清空并记一次重置（界面提示一次）；REFUSE 模式回 WORLD_INTERACT_WRONG_ORDER，进度照回执保留。中间步骤只在服务端的
// 地图循环里，换图或断线后服务端已清空，调用方此时 clearGroups。
import { create } from "@bufbuild/protobuf";
import type { ErrorCode } from "../../gen/shj/v1/errors_pb";
import { InteractRequestSchema, type InteractReceipt } from "../../gen/shj/v1/world_npc_pb";
import type { TutorialNet } from "../tutorial-commands";

export interface InteractState {
  /** 已发出、在等回执的交互点；没有为 null。 */
  readonly pendingMarkerId: string | null;
  /** 最近一次被拒的交互点与原因；新请求时清掉。结果未知不算被拒（没有原因）。 */
  readonly lastError: { readonly markerId: string; readonly code: ErrorCode } | null;
  /** 按顺序交互组的进度（组 ID → 服务端给的进度）。 */
  readonly groups: ReadonlyMap<string, GroupProgress>;
  /** 最近一次顺序错误重置（每次是新对象，界面按引用判断要不要再提示）；没有为 null。 */
  readonly lastReset: { readonly groupId: string; readonly markerId: string } | null;
}

export interface GroupProgress {
  /** 已按顺序完成的交互点（按完成先后）；界面把它们显示为已激活，组内其余回初始。 */
  readonly doneMarkerIds: readonly string[];
  readonly completed: boolean;
}

export interface InteractCommands {
  get(): InteractState;
  subscribe(listener: () => void): () => void;
  interact(markerId: string): void;
  /** 清空交互组进度（换图、断线重连）。 */
  clearGroups(): void;
  dispose(): void;
}

const INITIAL: InteractState = { pendingMarkerId: null, lastError: null, groups: new Map(), lastReset: null };

/** 回执里的组进度并进状态：本组整份替换；顺序错误重置另记一次重置。 */
function withGroup(state: InteractState, r: InteractReceipt): Pick<InteractState, "groups" | "lastReset"> {
  const g = r.group;
  if (g === undefined || g.groupId === "") return { groups: state.groups, lastReset: state.lastReset };
  const groups = new Map(state.groups);
  groups.set(g.groupId, { doneMarkerIds: [...g.doneMarkerIds], completed: g.completed });
  return { groups, lastReset: g.orderReset ? { groupId: g.groupId, markerId: r.markerId } : state.lastReset };
}

export function createInteractCommands(net: TutorialNet): InteractCommands {
  let state = INITIAL;
  let pending: { readonly requestId: string; readonly markerId: string } | null = null;
  const listeners = new Set<() => void>();
  const set = (next: InteractState): void => {
    state = next;
    listeners.forEach((fn) => fn());
  };
  const settle = (code: ErrorCode | null, receipt?: InteractReceipt): void => {
    const markerId = pending?.markerId ?? "";
    pending = null;
    const group = receipt === undefined ? { groups: state.groups, lastReset: state.lastReset } : withGroup(state, receipt);
    set({ ...state, ...group, pendingMarkerId: null, lastError: code === null ? null : { markerId, code } });
  };
  const offDown = net.subscribeDownlink(({ envelope, requestId }) => {
    if (pending === null || requestId !== pending.requestId) return;
    const payload = envelope.payload;
    if (payload.case === "interactReceipt") settle(payload.value.accepted ? null : payload.value.errorCode, payload.value);
    else if (payload.case === "error") settle(payload.value.code);
  });
  const offIssue = net.subscribeIssues((issue) => {
    if (pending !== null && issue.requestId === pending.requestId) settle(null);
  });
  return {
    get: () => state,
    subscribe(listener) {
      listeners.add(listener);
      return () => listeners.delete(listener);
    },
    interact(markerId) {
      if (pending !== null) return;
      const requestId = net.sendIntent({ case: "interactRequest", value: create(InteractRequestSchema, { markerId }) });
      pending = { requestId, markerId };
      set({ ...state, pendingMarkerId: markerId, lastError: null });
    },
    clearGroups() {
      if (state.groups.size > 0) set({ ...state, groups: new Map() });
    },
    dispose() {
      offDown();
      offIssue();
      listeners.clear();
    },
  };
}
