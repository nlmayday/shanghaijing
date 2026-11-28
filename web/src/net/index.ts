// 网络层对外接口。界面与状态层只从这里取，不直接碰编解码细节。
export {
  CLIENT_PROTOCOL_VERSION,
  createDecoder,
  encodeEnvelope,
  evaluateHandshake,
  type ConnectionParams,
  type DecodedFrame,
  type Decoder,
  type EncodeResult,
  type HandshakeOutcome,
  type KnownPayload,
  type OutgoingFrame,
} from "./codec";
export { createRequestIdGenerator, sequentialRequestIds, type RequestIdGenerator } from "./request-id";
