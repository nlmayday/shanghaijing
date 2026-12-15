// 测试用假服务器：实现 SocketFactory，按脚本回握手、记录收到的帧、可以随时断开。不进正式构建。
import { create, fromBinary, toBinary } from "@bufbuild/protobuf";
import { EnvelopeSchema, HandshakeResponseSchema, HeartbeatAckSchema, ProtocolVersion, type Envelope } from "../../gen/shj/v1/common_pb";
import { ErrorCode, ErrorReplySchema } from "../../gen/shj/v1/errors_pb";
import type { KnownPayload } from "../codec";
import type { SocketFactory, SocketHandlers } from "../connection";

export interface FakeServerOptions {
  readonly heartbeatIntervalMs: number;
  readonly disconnectTimeoutMs: number;
  readonly maxFrameBytes: number;
  readonly requestTimeoutMs: number;
  readonly correctionThresholdMm: number;
}

export type HandshakeMode = "ok" | "incompatible" | "error" | "silent";

export interface FakeServer extends SocketFactory {
  /** 下一次连接：refuse 表示连不上。 */
  nextConnect: "accept" | "refuse";
  /** 握手响应里的断线重连字段（P1-B11）：上一连接已处理的最大上行 seq。 */
  resume: { known: boolean; lastSeq: bigint };
  handshake: HandshakeMode;
  /** handshake 为 error 时回的错误码。 */
  handshakeErrorCode: ErrorCode;
  /** 是否自动回心跳确认。 */
  ackHeartbeats: boolean;
  /** 握手响应里的服务端构建号；改它模拟重连前服务端重新部署。 */
  serverBuild: string;
  readonly received: Envelope[];
  readonly connections: number;
  drop(): void;
  push(payload: KnownPayload, requestId?: string): void;
  isOpen(): boolean;
  /** 执行排队中的连接打开事件（模拟真实套接字的异步打开）。 */
  flush(): void;
}

export function createFakeServer(options: FakeServerOptions): FakeServer {
  let current: { handlers: SocketHandlers; open: boolean } | null = null;
  let seq = 0n;
  let connections = 0;
  const received: Envelope[] = [];
  const queue: (() => void)[] = [];
  const queueOpen = (fn: () => void): void => {
    queue.push(fn);
  };

  const send = (payload: KnownPayload, requestId = ""): void => {
    if (!current?.open) return;
    seq += 1n;
    const env = create(EnvelopeSchema, { protocolVersion: ProtocolVersion.P1, seq, ack: 0n, requestId, payload });
    current.handlers.onMessage(toBinary(EnvelopeSchema, env));
  };

  const replyHandshake = (server: FakeServer): void => {
    if (server.handshake === "silent") return;
    if (server.handshake === "ok") {
      send({
        case: "handshakeResponse",
        value: create(HandshakeResponseSchema, {
          protocolVersion: ProtocolVersion.P1,
          minProtocolVersion: ProtocolVersion.P1,
          maxProtocolVersion: ProtocolVersion.P1,
          heartbeatIntervalMs: BigInt(options.heartbeatIntervalMs),
          disconnectTimeoutMs: BigInt(options.disconnectTimeoutMs),
          maxFrameBytes: options.maxFrameBytes,
          requestTimeoutMs: BigInt(options.requestTimeoutMs),
          correctionThresholdMm: BigInt(options.correctionThresholdMm),
          connectionId: `conn-${connections}`,
          resumeSeqKnown: server.resume.known,
          resumeLastSeq: server.resume.lastSeq,
          configHash: "cfg",
          serverBuild: server.serverBuild,
        }),
      });
      return;
    }
    const code = server.handshake === "incompatible" ? ErrorCode.VERSION_INCOMPATIBLE : server.handshakeErrorCode;
    send({ case: "error", value: create(ErrorReplySchema, { code }) });
  };

  const server: FakeServer = {
    nextConnect: "accept",
    resume: { known: false, lastSeq: 0n },
    handshake: "ok",
    handshakeErrorCode: ErrorCode.INTERNAL,
    ackHeartbeats: true,
    serverBuild: "build-a",
    received,
    get connections() {
      return connections;
    },
    open(_url, handlers) {
      const conn = { handlers, open: false };
      current = conn;
      const accept = server.nextConnect === "accept";
      queueOpen(() => {
        if (current !== conn) return;
        if (!accept) {
          handlers.onClose();
          return;
        }
        connections += 1;
        seq = 0n;
        conn.open = true;
        handlers.onOpen();
      });
      return {
        send(bytes) {
          if (!conn.open) return;
          const env = fromBinary(EnvelopeSchema, bytes);
          received.push(env);
          if (env.payload.case === "handshakeRequest") replyHandshake(server);
          if (env.payload.case === "heartbeat" && server.ackHeartbeats) {
            send({ case: "heartbeatAck", value: create(HeartbeatAckSchema, { clientTimeUnixMs: env.payload.value.clientTimeUnixMs }) });
          }
        },
        close() {
          conn.open = false;
        },
      };
    },
    drop() {
      if (!current?.open) return;
      current.open = false;
      current.handlers.onClose();
    },
    push: (payload, requestId) => send(payload, requestId),
    isOpen: () => current?.open ?? false,
    flush() {
      while (queue.length > 0) queue.shift()?.();
    },
  };
  return server;
}
