import { create, toBinary } from "@bufbuild/protobuf";
import { BinaryWriter, WireType } from "@bufbuild/protobuf/wire";
import { describe, expect, it } from "vitest";
import { EnvelopeSchema, HandshakeResponseSchema, HeartbeatSchema, PayloadClass, ProtocolVersion } from "../gen/shj/v1/common_pb";
import { ErrorCode, ErrorReplySchema } from "../gen/shj/v1/errors_pb";
import { CLIENT_PROTOCOL_VERSION, createDecoder, encodeEnvelope, evaluateHandshake, payloadClassOf } from "./codec";

const heartbeat = (ms: bigint) => ({ case: "heartbeat" as const, value: create(HeartbeatSchema, { clientTimeUnixMs: ms }) });

describe("信封编解码", () => {
  it("编码后再解码与原对象相等，序号、确认号、请求 ID 都保留", () => {
    const encoded = encodeEnvelope({ seq: 7n, ack: 3n, requestId: "s-42", payload: heartbeat(1700000000123n) }, 16384);
    if (!encoded.ok) throw new Error("编码失败");
    const decoder = createDecoder();
    const frame = decoder.decode(encoded.bytes);
    expect(frame?.envelope.seq).toBe(7n);
    expect(frame?.envelope.ack).toBe(3n);
    expect(frame?.envelope.requestId).toBe("s-42");
    expect(frame?.envelope.protocolVersion).toBe(CLIENT_PROTOCOL_VERSION);
    expect(frame?.envelope.payload.case).toBe("heartbeat");
    expect(frame?.envelope.payload.value).toMatchObject({ clientTimeUnixMs: 1700000000123n });
  });

  it("未知消息类型被丢弃并计数，不抛异常", () => {
    const known = toBinary(EnvelopeSchema, create(EnvelopeSchema, { seq: 1n, protocolVersion: 1 }));
    const w = new BinaryWriter();
    w.tag(1500, WireType.LengthDelimited).bytes(new Uint8Array([8, 1])); // 将来 B 线段的新消息
    const extra = w.finish();
    const bytes = new Uint8Array(known.length + extra.length);
    bytes.set(known);
    bytes.set(extra, known.length);
    const decoder = createDecoder();
    expect(decoder.decode(bytes)).toBeNull();
    expect(decoder.stats()).toEqual({ unknown: 1, malformed: 0 });
  });

  it("损坏的帧被丢弃并计数，不抛异常", () => {
    const decoder = createDecoder();
    expect(decoder.decode(new Uint8Array([0xff, 0xff, 0xff]))).toBeNull();
    expect(decoder.stats()).toEqual({ unknown: 0, malformed: 1 });
  });

  it("超过单帧上限的消息拒绝发送并返回错误", () => {
    const big = create(ErrorReplySchema, { code: ErrorCode.INTERNAL, detail: "x".repeat(200) });
    const result = encodeEnvelope({ seq: 1n, ack: 0n, requestId: "", payload: { case: "error", value: big } }, 64);
    expect(result.ok).toBe(false);
    if (result.ok) return;
    expect(result.error).toBe("frame-too-large");
    expect(result.size).toBeGreaterThan(64);
    expect(result.limit).toBe(64);
  });

  it("刚好等于上限时可以发送", () => {
    const probe = encodeEnvelope({ seq: 1n, ack: 0n, requestId: "r", payload: heartbeat(1n) }, 1 << 20);
    if (!probe.ok) throw new Error("编码失败");
    expect(encodeEnvelope({ seq: 1n, ack: 0n, requestId: "r", payload: heartbeat(1n) }, probe.bytes.length).ok).toBe(true);
    expect(encodeEnvelope({ seq: 1n, ack: 0n, requestId: "r", payload: heartbeat(1n) }, probe.bytes.length - 1).ok).toBe(false);
  });
});

const P1: number = ProtocolVersion.P1;

describe("握手结果", () => {
  const response = (min: number, max: number) =>
    create(HandshakeResponseSchema, {
      protocolVersion: ProtocolVersion.P1,
      minProtocolVersion: min,
      maxProtocolVersion: max,
      heartbeatIntervalMs: 5000n,
      disconnectTimeoutMs: 15000n,
      maxFrameBytes: 16384,
      requestTimeoutMs: 10000n,
      correctionThresholdMm: 1000n,
      pathMaxPoints: 16,
      connectionId: "c1",
      configHash: "h",
    });

  it("兼容：进入在线并带上服务端下发的心跳、帧上限、请求超时、纠偏阈值与路点上限", () => {
    const r = evaluateHandshake({ case: "handshakeResponse", value: response(P1, P1) });
    expect(r).toEqual({
      status: "ok",
      params: {
        heartbeatIntervalMs: 5000,
        disconnectTimeoutMs: 15000,
        maxFrameBytes: 16384,
        requestTimeoutMs: 10000,
        correctionThresholdMm: 1000,
        pathMaxPoints: 16,
      },
      connectionId: "c1",
      configHash: "h",
      resumeSeqKnown: false,
      serverBuild: "",
      resumeLastSeq: 0n,
    });
  });

  it("重连字段：服务端已知上一连接已处理的 seq 时原样带出", () => {
    const value = response(P1, P1);
    value.resumeSeqKnown = true;
    value.resumeLastSeq = 42n;
    const r = evaluateHandshake({ case: "handshakeResponse", value });
    expect(r.status === "ok" && [r.resumeSeqKnown, r.resumeLastSeq]).toEqual([true, 42n]);
  });

  it("服务端回 VERSION_INCOMPATIBLE：需要升级，并给出文案键", () => {
    const err = create(ErrorReplySchema, { code: ErrorCode.VERSION_INCOMPATIBLE });
    expect(evaluateHandshake({ case: "error", value: err })).toEqual({
      status: "upgrade-required",
      copyKey: "loc.err.version_incompatible",
    });
  });

  it("服务端窗口不含本客户端版本：同样需要升级", () => {
    expect(evaluateHandshake({ case: "handshakeResponse", value: response(P1 + 1, P1 + 2) }).status).toBe("upgrade-required");
  });

  it("其他错误：握手失败，文案键取错误码映射", () => {
    const err = create(ErrorReplySchema, { code: ErrorCode.INTERNAL });
    expect(evaluateHandshake({ case: "error", value: err })).toEqual({ status: "failed", copyKey: "loc.err.internal", errorCode: ErrorCode.INTERNAL });
  });

  it("握手参数缺失或非法（为 0）时视为失败，不用默认值顶替", () => {
    const bad = response(P1, P1);
    bad.heartbeatIntervalMs = 0n;
    expect(evaluateHandshake({ case: "handshakeResponse", value: bad }).status).toBe("failed");
  });

  it("折线路点上限为 0 表示配置未给出、不限制，握手照常成功（DEC-2026-129）", () => {
    const r = response(P1, P1);
    r.pathMaxPoints = 0;
    const out = evaluateHandshake({ case: "handshakeResponse", value: r });
    expect(out.status === "ok" && out.params.pathMaxPoints).toBe(0);
  });

  it("请求超时缺失、不小于断线时长，或纠偏阈值缺失时视为失败（DEC-2026-116、120②）", () => {
    const cases: ((r: ReturnType<typeof response>) => void)[] = [
      (r) => (r.requestTimeoutMs = 0n),
      (r) => (r.requestTimeoutMs = r.disconnectTimeoutMs),
      (r) => (r.requestTimeoutMs = r.disconnectTimeoutMs + 1n),
      (r) => (r.correctionThresholdMm = 0n),
    ];
    for (const mutate of cases) {
      const bad = response(P1, P1);
      mutate(bad);
      expect(evaluateHandshake({ case: "handshakeResponse", value: bad }).status).toBe("failed");
    }
  });
});

describe("负载分类", () => {
  it("分类取自协议描述符的 payload_class 选项，不上线传输", () => {
    expect(payloadClassOf("heartbeat")).toBe(PayloadClass.CONTROL);
    expect(payloadClassOf("disconnectNotice")).toBe(PayloadClass.CONTROL);
    expect(payloadClassOf("moveIntent")).toBe(PayloadClass.MOVE);
    expect(payloadClassOf("moveStop")).toBe(PayloadClass.MOVE);
    expect(payloadClassOf("skillSubmit")).toBe(PayloadClass.SKILL);
    expect(payloadClassOf("enterWorldRequest")).toBe(PayloadClass.WORLD_COMMAND);
    expect(payloadClassOf("worldTickUpdate")).toBe(PayloadClass.WORLD_STATE);
    expect(payloadClassOf("sessionTakenOver")).toBe(PayloadClass.NOTICE);
  });
});
