// 网络层对上层的门面：发送意图、订阅下行、连接状态（P1-C01）。
// 界面与状态层只依赖这里；客户端只发意图，不发结果（AGENTS.md §4）。网络层不引用任何界面模块。
import type { DecodedFrame, KnownPayload } from "./codec";
import {
  createConnection,
  type ConnectionDeps,
  type ConnectionState,
  type RequestIssue,
  type RequestStatus,
} from "./connection";

export interface DownlinkMessage {
  /** push：服务端主动下发；response：对某条意图的回复，requestId 与发送时返回的一致。 */
  readonly kind: "push" | "response";
  readonly requestId: string;
  readonly envelope: DecodedFrame["envelope"];
}

/** 意图发送过程中的问题：unknown 结果未知（先查询再重试）；其余是没有发出去。 */
export interface IntentIssue {
  readonly kind: "unknown" | RequestIssue;
  readonly requestId: string;
}

export interface NetClient {
  /** 发送意图。返回请求 ID，移动类意图没有请求 ID，返回空串。requestId 给了就用它（资产命令，见 Connection.send）。 */
  sendIntent(payload: KnownPayload, requestId?: string): string;
  subscribeDownlink(listener: (message: DownlinkMessage) => void): () => void;
  subscribeState(listener: (state: ConnectionState) => void): () => void;
  getState(): ConnectionState;
  subscribeIssues(listener: (issue: IntentIssue) => void): () => void;
  intentStatus(requestId: string): RequestStatus;
  /** 上层查询过未知意图的结果后调用，之后才允许 retryIntent。 */
  markQueried(requestId: string): boolean;
  retryIntent(requestId: string): boolean;
  connect(): void;
  disconnect(): void;
  /** “已放弃”之后由玩家触发的手动重试。 */
  retry(): void;
}

export function createNetClient(deps: ConnectionDeps): NetClient {
  const conn = createConnection(deps);
  return {
    sendIntent: (payload, requestId) => conn.send(payload, requestId),
    subscribeDownlink(listener) {
      const offPush = conn.onPush((envelope) => listener({ kind: "push", requestId: "", envelope: envelope.envelope }));
      const offResponse = conn.onResponse((requestId, frame) => listener({ kind: "response", requestId, envelope: frame.envelope }));
      return () => {
        offPush();
        offResponse();
      };
    },
    subscribeState: conn.subscribe,
    getState: conn.getState,
    subscribeIssues(listener) {
      const offUnknown = conn.onUnknown((requestId) => listener({ kind: "unknown", requestId }));
      const offError = conn.onRequestError((requestId, kind) => listener({ kind, requestId }));
      return () => {
        offUnknown();
        offError();
      };
    },
    intentStatus: conn.requestStatus,
    markQueried: conn.markQueried,
    retryIntent: conn.retryUnknown,
    connect: conn.connect,
    disconnect: conn.disconnect,
    retry: conn.retry,
  };
}
