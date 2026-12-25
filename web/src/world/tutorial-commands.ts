// 教学的单项跳过、重看与帮助列表（P2-B15 接线；14 §7.2–§7.3；DEC-2026-157⑥⑦）。
// 三条都是世界命令，按信封请求 ID 收回执（TutorialCommandReceipt）或列表（TutorialHelpList）。
// 受理后的进度变化只认 TutorialStepUpdate；这里只记“发出、等回执”和被拒的错误码，不自己推进步骤。
import { create } from "@bufbuild/protobuf";
import type { ErrorCode } from "../gen/shj/v1/errors_pb";
import {
  TutorialFlowState,
  TutorialHelpRequestSchema,
  TutorialReplaySchema,
  TutorialSkipItemSchema,
  type TutorialHelpEntry as PbHelpEntry,
} from "../gen/shj/v1/world_progress_pb";
import type { NetClient } from "../net/client";
import type { KnownPayload } from "../net/codec";
import type { HelpEntryState, TutorialHelpEntry } from "../app/panels/tutorial/tutorial-model";

export type TutorialNet = Pick<NetClient, "subscribeDownlink" | "subscribeIssues"> & {
  sendIntent(payload: KnownPayload): string;
};

export type HelpPhase = "idle" | "loading" | "ready" | "error";

export interface TutorialCommandError {
  readonly flowId: string;
  readonly code: ErrorCode;
}

export interface TutorialCommandsState {
  readonly help: { readonly phase: HelpPhase; readonly entries: readonly TutorialHelpEntry[] };
  /** 已发出重看、等回执的流程。 */
  readonly replayingId: string | null;
  /** 已发出单项跳过、等回执的流程。 */
  readonly skippingId: string | null;
  /** 最近一次被拒的命令（下一次发命令时清掉）。 */
  readonly lastError: TutorialCommandError | null;
}

export interface TutorialCommands {
  get(): TutorialCommandsState;
  subscribe(listener: () => void): () => void;
  requestHelp(): void;
  replay(flowId: string): void;
  skipItem(flowId: string): void;
  dispose(): void;
}

const STATE_OF: Readonly<Partial<Record<TutorialFlowState, HelpEntryState>>> = {
  [TutorialFlowState.LOCKED]: "locked",
  [TutorialFlowState.AVAILABLE]: "available",
  [TutorialFlowState.IN_PROGRESS]: "in_progress",
  [TutorialFlowState.COMPLETED]: "done",
  [TutorialFlowState.SKIPPED]: "skipped",
};

function entryOf(e: PbHelpEntry): TutorialHelpEntry {
  const base = { flowId: e.flowId, titleKey: e.titleKey, state: STATE_OF[e.state] ?? "locked", canReplay: e.canReplay };
  return e.unlockHintKey === "" ? base : { ...base, lockedReasonKey: e.unlockHintKey };
}

type Pending = { readonly kind: "help" } | { readonly kind: "replay" | "skip"; readonly flowId: string };

const INITIAL: TutorialCommandsState = { help: { phase: "idle", entries: [] }, replayingId: null, skippingId: null, lastError: null };

export function createTutorialCommands(net: TutorialNet): TutorialCommands {
  let state = INITIAL;
  const pending = new Map<string, Pending>();
  const listeners = new Set<() => void>();
  const set = (next: Partial<TutorialCommandsState>): void => {
    state = { ...state, ...next };
    listeners.forEach((fn) => fn());
  };
  const settle = (p: Pending, error: ErrorCode | null): void => {
    if (p.kind === "help") {
      set({ help: { phase: "error", entries: state.help.entries } });
      return;
    }
    const lastError = error === null ? null : { flowId: p.flowId, code: error };
    set(p.kind === "replay" ? { replayingId: null, lastError } : { skippingId: null, lastError });
  };
  const offDown = net.subscribeDownlink(({ envelope, requestId }) => {
    const p = pending.get(requestId);
    if (p === undefined) return;
    const payload = envelope.payload;
    if (payload.case === "tutorialHelpList" && p.kind === "help") {
      pending.delete(requestId);
      set({ help: { phase: "ready", entries: payload.value.entries.map(entryOf) } });
    } else if (payload.case === "tutorialCommandReceipt") {
      pending.delete(requestId);
      settle(p, payload.value.accepted ? null : payload.value.errorCode);
    } else if (payload.case === "error") {
      pending.delete(requestId);
      settle(p, payload.value.code);
    }
  });
  const offIssue = net.subscribeIssues((issue) => {
    const p = pending.get(issue.requestId);
    if (p === undefined) return;
    pending.delete(issue.requestId);
    settle(p, null);
  });
  const send = (payload: KnownPayload, p: Pending): void => {
    pending.set(net.sendIntent(payload), p);
  };
  return {
    get: () => state,
    subscribe(listener) {
      listeners.add(listener);
      return () => listeners.delete(listener);
    },
    requestHelp() {
      send({ case: "tutorialHelpRequest", value: create(TutorialHelpRequestSchema) }, { kind: "help" });
      set({ help: { phase: "loading", entries: state.help.entries } });
    },
    replay(flowId) {
      send({ case: "tutorialReplay", value: create(TutorialReplaySchema, { flowId }) }, { kind: "replay", flowId });
      set({ replayingId: flowId, lastError: null });
    },
    skipItem(flowId) {
      send({ case: "tutorialSkipItem", value: create(TutorialSkipItemSchema, { flowId }) }, { kind: "skip", flowId });
      set({ skippingId: flowId, lastError: null });
    },
    dispose() {
      offDown();
      offIssue();
      listeners.clear();
    },
  };
}
