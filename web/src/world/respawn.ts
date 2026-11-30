// 复活请求的界面状态（P1-C12）：发请求、等结果、失败时给出原因。
// 复活结果本身（位置、生命、灵力）由状态层从 RespawnResult 写入；这里只管按钮的等待与失败显示。
import { create } from "@bufbuild/protobuf";
import { ErrorCode } from "../gen/shj/v1/errors_pb";
import { RespawnChoice, RespawnRequestSchema } from "../gen/shj/v1/world_pb";
import type { NetClient } from "../net";
import type { RespawnUi } from "./hud-source";

export type RespawnNet = Pick<NetClient, "sendIntent" | "subscribeDownlink" | "subscribeIssues" | "markQueried" | "retryIntent">;

export interface RespawnController {
  ui(): RespawnUi;
  /** 玩家点复活。 */
  request(): void;
  dispose(): void;
}

export function createRespawnController(net: RespawnNet, copyOf: (code: number) => string, onChange: () => void): RespawnController {
  let ui: RespawnUi = { pending: false, failure: null };
  let requestId: string | null = null;
  /** 结果未知的请求：重试时沿用同一个请求 ID，服务端按它幂等。 */
  let unknownId: string | null = null;

  const set = (next: RespawnUi): void => {
    ui = next;
    onChange();
  };
  const fail = (code: number): void => {
    requestId = null;
    set({ pending: false, failure: copyOf(code) });
  };

  const offDown = net.subscribeDownlink((message) => {
    if (requestId === null || message.requestId !== requestId) return;
    const { payload } = message.envelope;
    if (payload.case === "respawnResult") {
      requestId = null;
      set({ pending: false, failure: null });
    } else if (payload.case === "error") {
      fail(payload.value.code);
    }
  });

  const offIssues = net.subscribeIssues((issue) => {
    if (requestId === null || issue.requestId !== requestId) return;
    if (issue.kind === "unknown") {
      unknownId = requestId;
      fail(ErrorCode.TIMEOUT);
    } else {
      fail(ErrorCode.UNAVAILABLE);
    }
  });

  return {
    ui: () => ui,
    request() {
      if (ui.pending) return;
      // 当前权威状态仍显示倒下，就是“查询”的结果：确认没复活成功后才重试原请求。
      if (unknownId !== null && net.markQueried(unknownId) && net.retryIntent(unknownId)) {
        requestId = unknownId;
        unknownId = null;
        set({ pending: true, failure: null });
        return;
      }
      unknownId = null;
      requestId = net.sendIntent({ case: "respawnRequest", value: create(RespawnRequestSchema, { choice: RespawnChoice.NEAREST_POINT }) });
      set({ pending: true, failure: null });
    },
    dispose() {
      offDown();
      offIssues();
    },
  };
}
