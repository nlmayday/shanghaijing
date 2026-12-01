// 测试用网络替身（不进正式构建）：记录发出的意图，手动推下行、问题与连接状态。
import { create } from "@bufbuild/protobuf";
import { EnvelopeSchema } from "../../../gen/shj/v1/common_pb";
import type { ConnectionParams, ConnectionState, DownlinkMessage, IntentIssue, KnownPayload } from "../../../net";
import type { AssetNet } from "../session";

export const TEST_NET_PARAMS: ConnectionParams = {
  heartbeatIntervalMs: 1000,
  disconnectTimeoutMs: 3000,
  maxFrameBytes: 4096,
  requestTimeoutMs: 2500,
  correctionThresholdMm: 1000,
  pathMaxPoints: 0,
};

export interface SentIntent {
  readonly requestId: string;
  readonly payload: KnownPayload;
}

export interface FakeAssetNet extends AssetNet {
  readonly sent: SentIntent[];
  /** 下行：不给请求 ID 是推送，给了是对那条请求的回复。 */
  deliver(payload: KnownPayload, requestId?: string): void;
  issue(issue: IntentIssue): void;
  setStatus(status: ConnectionState["status"]): void;
  sentOf(c: KnownPayload["case"]): readonly SentIntent[];
}

export function createFakeAssetNet(): FakeAssetNet {
  let auto = 0;
  let state: ConnectionState = { status: "online", attempt: 0, params: TEST_NET_PARAMS };
  const sent: SentIntent[] = [];
  const downs = new Set<(m: DownlinkMessage) => void>();
  const issues = new Set<(i: IntentIssue) => void>();
  const states = new Set<(s: ConnectionState) => void>();
  return {
    sent,
    sendIntent(payload, requestId) {
      auto += 1;
      const id = requestId ?? `net-${auto}`;
      sent.push({ requestId: id, payload });
      return id;
    },
    subscribeDownlink(fn) {
      downs.add(fn);
      return () => downs.delete(fn);
    },
    subscribeIssues(fn) {
      issues.add(fn);
      return () => issues.delete(fn);
    },
    subscribeState(fn) {
      states.add(fn);
      return () => states.delete(fn);
    },
    getState: () => state,
    deliver(payload, requestId = "") {
      const envelope = create(EnvelopeSchema, { requestId, payload }) as DownlinkMessage["envelope"];
      downs.forEach((fn) => fn({ kind: requestId === "" ? "push" : "response", requestId, envelope }));
    },
    issue(i) {
      issues.forEach((fn) => fn(i));
    },
    setStatus(status) {
      state = status === "online" ? { status, attempt: 0, params: TEST_NET_PARAMS } : { status, attempt: 1 };
      states.forEach((fn) => fn(state));
    },
    sentOf(c) {
      return sent.filter((s) => s.payload.case === c);
    },
  };
}
