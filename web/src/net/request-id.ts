// 请求 ID：客户端为每个命令生成，重连重发时保持不变，服务端以它做幂等键（common.proto Envelope.request_id）。
// 格式：<会话前缀>-<序号>。会话前缀每次启动随机生成，序号单调递增。

export type RequestIdGenerator = () => string;

/** UUID 形式的随机会话前缀。用 getRandomValues 而不用 randomUUID：后者只在安全上下文（https）可用。 */
export function randomSessionId(): string {
  const b = crypto.getRandomValues(new Uint8Array(16));
  b[6] = ((b[6] ?? 0) & 0x0f) | 0x40;
  b[8] = ((b[8] ?? 0) & 0x3f) | 0x80;
  const hex = Array.from(b, (x) => x.toString(16).padStart(2, "0")).join("");
  return `${hex.slice(0, 8)}-${hex.slice(8, 12)}-${hex.slice(12, 16)}-${hex.slice(16, 20)}-${hex.slice(20)}`;
}

export function createRequestIdGenerator(sessionPrefix: () => string = randomSessionId): RequestIdGenerator {
  const prefix = sessionPrefix();
  let seq = 0;
  return () => {
    seq += 1;
    return `${prefix}-${seq}`;
  };
}

/** 测试用确定性实现。 */
export function sequentialRequestIds(prefix: string): RequestIdGenerator {
  return createRequestIdGenerator(() => prefix);
}
