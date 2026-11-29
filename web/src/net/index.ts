// 网络层对外接口。界面与状态层只从这里取，不直接碰编解码细节。
// 对上层只有三类能力：发送意图、订阅下行、连接状态（见 client.ts 的 NetClient）。
export {
  CLIENT_PROTOCOL_VERSION,
  createDecoder,
  encodeEnvelope,
  evaluateHandshake,
  payloadClassOf,
  type ConnectionParams,
  type DecodedFrame,
  type Decoder,
  type EncodeResult,
  type HandshakeOutcome,
  type KnownPayload,
  type OutgoingFrame,
} from "./codec";
export { createNetClient, type DownlinkMessage, type IntentIssue, type NetClient } from "./client";
export { describeError, disconnectAction, type DisconnectAction, type ErrorPresentation } from "./errors";
export { createRequestIdGenerator, sequentialRequestIds, type RequestIdGenerator } from "./request-id";
export {
  createConnection,
  reconnectDelayMs,
  TRANSITIONS,
  type Clock,
  type Connection,
  type ConnectionState,
  type ConnectionStatus,
  type ReconnectPolicy,
  type RequestIssue,
  type RequestStatus,
  type SocketFactory,
} from "./connection";
