// 任务交互的上行（P2-S07f）：InteractRequest 按信封请求 ID 收 InteractReceipt。只管按钮状态（处理中）与拒绝原因；
// 受理后任务进度照常由服务端的任务同步更新。结果未知或断线重连后不重发同一个请求 ID，玩家再按一次就是新请求。
import { create } from "@bufbuild/protobuf";
import type { ErrorCode } from "../../gen/shj/v1/errors_pb";
import { InteractRequestSchema } from "../../gen/shj/v1/world_npc_pb";
import type { TutorialNet } from "../tutorial-commands";

export interface InteractState {
  /** 已发出、在等回执的交互点；没有为 null。 */
  readonly pendingMarkerId: string | null;
  /** 最近一次被拒的交互点与原因；新请求时清掉。结果未知不算被拒（没有原因）。 */
  readonly lastError: { readonly markerId: string; readonly code: ErrorCode } | null;
}

export interface InteractCommands {
  get(): InteractState;
  subscribe(listener: () => void): () => void;
  interact(markerId: string): void;
  dispose(): void;
}

const INITIAL: InteractState = { pendingMarkerId: null, lastError: null };

export function createInteractCommands(net: TutorialNet): InteractCommands {
  let state = INITIAL;
  let pending: { readonly requestId: string; readonly markerId: string } | null = null;
  const listeners = new Set<() => void>();
  const set = (next: InteractState): void => {
    state = next;
    listeners.forEach((fn) => fn());
  };
  const settle = (code: ErrorCode | null): void => {
    const markerId = pending?.markerId ?? "";
    pending = null;
    set({ pendingMarkerId: null, lastError: code === null ? null : { markerId, code } });
  };
  const offDown = net.subscribeDownlink(({ envelope, requestId }) => {
    if (pending === null || requestId !== pending.requestId) return;
    const payload = envelope.payload;
    if (payload.case === "interactReceipt") settle(payload.value.accepted ? null : payload.value.errorCode);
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
      set({ pendingMarkerId: markerId, lastError: null });
    },
    dispose() {
      offDown();
      offIssue();
      listeners.clear();
    },
  };
}
