// 协议编解码与信封（05_technology/01 §4.1、§7；common.proto）。纯函数，不碰套接字。
import { create, fromBinary, getOption, toBinary } from "@bufbuild/protobuf";
import {
  EnvelopeSchema,
  payload_class,
  PayloadClass,
  ProtocolVersion,
  type Envelope,
} from "../gen/shj/v1/common_pb";
import type { CopyKey } from "../i18n";
import { errorCopyKey } from "../i18n/errors";
import { disconnectAction } from "./errors";

/** 本客户端实现的协议版本。 */
export const CLIENT_PROTOCOL_VERSION: number = ProtocolVersion.P1;

const CLASS_BY_CASE: ReadonlyMap<string, PayloadClass> = new Map(
  EnvelopeSchema.oneofs.flatMap((o) => o.fields).map((f) => [f.localName, getOption(f, payload_class)] as const),
);

/** 负载分类：从协议描述符的 payload_class 选项查，不在线上传输。 */
export function payloadClassOf(payloadCase: KnownPayload["case"]): PayloadClass {
  return CLASS_BY_CASE.get(payloadCase) ?? PayloadClass.UNSPECIFIED;
}

export type Payload = Envelope["payload"];
/** 有内容的负载（发出去的每一帧都必须有）。 */
export type KnownPayload = Exclude<Payload, { case: undefined }>;

export interface OutgoingFrame {
  readonly seq: bigint;
  readonly ack: bigint;
  readonly requestId: string;
  readonly payload: KnownPayload;
}

export type EncodeResult =
  | { readonly ok: true; readonly bytes: Uint8Array }
  | { readonly ok: false; readonly error: "frame-too-large"; readonly size: number; readonly limit: number };

/** 编码一帧。超过单帧上限（握手下发的 max_frame_bytes）时拒绝发送，不截断。 */
export function encodeEnvelope(frame: OutgoingFrame, maxFrameBytes: number): EncodeResult {
  const message = create(EnvelopeSchema, {
    protocolVersion: CLIENT_PROTOCOL_VERSION,
    seq: frame.seq,
    ack: frame.ack,
    requestId: frame.requestId,
    payload: frame.payload,
  });
  const bytes = toBinary(EnvelopeSchema, message);
  if (bytes.length > maxFrameBytes) {
    return { ok: false, error: "frame-too-large", size: bytes.length, limit: maxFrameBytes };
  }
  return { ok: true, bytes };
}

export interface DecodedFrame {
  readonly envelope: Envelope & { readonly payload: KnownPayload };
}

export interface DecodeStats {
  readonly unknown: number;
  readonly malformed: number;
}

export interface Decoder {
  /** 解出一帧；未知消息类型与损坏的帧返回 null 并计数，从不抛异常。 */
  decode(bytes: Uint8Array): DecodedFrame | null;
  stats(): DecodeStats;
}

export function createDecoder(): Decoder {
  let unknown = 0;
  let malformed = 0;
  return {
    decode(bytes) {
      let envelope: Envelope;
      try {
        envelope = fromBinary(EnvelopeSchema, bytes);
      } catch {
        malformed += 1;
        return null;
      }
      if (envelope.payload.case === undefined) {
        // 服务端比客户端新：负载编号本客户端不认识（字段只增不改，旧客户端丢弃即可）。
        unknown += 1;
        return null;
      }
      return { envelope: envelope as DecodedFrame["envelope"] };
    },
    stats: () => ({ unknown, malformed }),
  };
}

/** 握手下发的连接参数，取自服务端配置，客户端不写死（common.proto HandshakeResponse）。 */
export interface ConnectionParams {
  readonly heartbeatIntervalMs: number;
  readonly disconnectTimeoutMs: number;
  readonly maxFrameBytes: number;
  /** 已发未答的请求多久标“未知”（DEC-2026-116），小于 disconnectTimeoutMs。 */
  readonly requestTimeoutMs: number;
  /** 本地预测的纠偏阈值，毫米（DEC-2026-120②，anti_cheat_rules.client_correction_m）。 */
  readonly correctionThresholdMm: number;
  /** 折线移动意图最多几个路点（DEC-2026-129，anti_cheat_rules.path_max_points）；0 表示不限制。供路径分段提交使用。 */
  readonly pathMaxPoints: number;
}

export type HandshakeOutcome =
  | {
      readonly status: "ok";
      readonly params: ConnectionParams;
      readonly connectionId: string;
      readonly configHash: string;
      /** 服务端构建号（部署的提交）；重连时与第一次比较，判断是否需要刷新页面。 */
      readonly serverBuild: string;
      /** 断线重连（P1-B11）：服务端是否知道上一连接已处理到哪个 seq，以及那个 seq。 */
      readonly resumeSeqKnown: boolean;
      readonly resumeLastSeq: bigint;
    }
  | { readonly status: "upgrade-required"; readonly copyKey: CopyKey }
  | { readonly status: "session-lost"; readonly copyKey: CopyKey; readonly errorCode: number }
  | { readonly status: "failed"; readonly copyKey: CopyKey; readonly errorCode?: number };

const UPGRADE: HandshakeOutcome = { status: "upgrade-required", copyKey: "loc.err.version_incompatible" };
const BAD_REPLY: HandshakeOutcome = { status: "failed", copyKey: "loc.err.unspecified" };

/** 判定握手结果：服务端回的第一帧负载。 */
export function evaluateHandshake(payload: Payload): HandshakeOutcome {
  if (payload.case === "error") {
    const { code } = payload.value;
    const action = disconnectAction(code);
    if (action === "upgrade") return UPGRADE;
    const copyKey = errorCopyKey(code);
    if (action === "session-lost") return { status: "session-lost", copyKey, errorCode: code };
    return { status: "failed", copyKey, errorCode: code };
  }
  if (payload.case !== "handshakeResponse") return BAD_REPLY;
  const r = payload.value;
  if (CLIENT_PROTOCOL_VERSION < r.minProtocolVersion || CLIENT_PROTOCOL_VERSION > r.maxProtocolVersion) return UPGRADE;
  const params: ConnectionParams = {
    heartbeatIntervalMs: Number(r.heartbeatIntervalMs),
    disconnectTimeoutMs: Number(r.disconnectTimeoutMs),
    maxFrameBytes: r.maxFrameBytes,
    requestTimeoutMs: Number(r.requestTimeoutMs),
    correctionThresholdMm: Number(r.correctionThresholdMm),
    pathMaxPoints: r.pathMaxPoints,
  };
  const valid =
    params.heartbeatIntervalMs > 0 &&
    params.disconnectTimeoutMs > params.heartbeatIntervalMs &&
    params.maxFrameBytes > 0 &&
    params.requestTimeoutMs > 0 &&
    params.requestTimeoutMs < params.disconnectTimeoutMs &&
    params.correctionThresholdMm > 0;
  if (!valid) return BAD_REPLY;
  return { status: "ok", params, connectionId: r.connectionId, configHash: r.configHash, serverBuild: r.serverBuild, resumeSeqKnown: r.resumeSeqKnown, resumeLastSeq: r.resumeLastSeq };
}
