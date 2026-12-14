import type { UiEvent } from "./ui-events";

export interface Envelope {
  readonly platform: "WEB_PC" | "WEB_MOBILE";
  readonly deviceTier: "LOW" | "MID" | "HIGH";
  readonly inputType: string;
}

export interface SenderConfig {
  readonly maxBatch: number;
  readonly maxBodyBytes: number;
  readonly flushIntervalMs: number;
  readonly queueLimit: number;
  readonly backoffBaseMs: number;
  readonly backoffMaxMs: number;
  readonly sampleRates: Readonly<Record<string, number>>;
}

export interface SenderDeps {
  readonly url: string;
  readonly getToken: () => string | null;
  readonly fetch: typeof fetch;
  readonly now: () => number;
  readonly random: () => number;
  readonly setTimer: (fn: () => void, ms: number) => () => void;
  readonly envelope: Envelope;
  readonly config: SenderConfig;
}

export interface SenderStats {
  readonly sent: number;
  readonly dropped: number;
  readonly queued: number;
}

export interface Sender {
  emit(event: UiEvent): void;
  flush(): Promise<void>;
  stats(): SenderStats;
  stop(): void;
}

/** 登记为客户端产出的事件（server/internal/telemetry/events.yaml 的 producer: client，测试对照）。 */
export const CLIENT_EVENT_NAMES: readonly string[] = [
  "character.creation.started",
  "combat.telegraph.visible",
  "ui.screen.opened",
  "ui.screen.loaded",
  "ui.action.submitted",
  "ui.action.resulted",
  "ui.error.presented",
  "client.network.changed",
  "client.performance.sampled",
  "ui.confirm.decided",
  "ui.flow.progressed",
  "asset.instance.inspected",
  "navigation.route.result",
  "dialogue.line.presented",
];

const SCHEMA_VERSION = 1;
const STABLE_ID = /^[A-Za-z0-9][A-Za-z0-9_.:-]{0,63}$/u;
// 与服务端登记清单的禁用字段词一致：口令、令牌、实名、聊天正文类。
const FORBIDDEN_KEY = /pass(word|wd)?|token|secret|credential|real_?name|id_?card|chat|message|msg/iu;
const ID_FIELDS = ["screen_id", "action_id"] as const;

interface WireEvent {
  readonly name: string;
  readonly schema_version: number;
  readonly occurred_at_ms: number;
  readonly platform: string;
  readonly device_tier: string;
  readonly input_type: string;
  readonly fields: Readonly<Record<string, unknown>>;
}

function acceptable(fields: Readonly<Record<string, unknown>>, token: string | null): boolean {
  for (const [k, v] of Object.entries(fields)) {
    if (FORBIDDEN_KEY.test(k)) return false;
    if (typeof v === "string" && token !== null && token !== "" && v.includes(token)) return false;
  }
  return ID_FIELDS.every((k) => {
    const v = fields[k];
    return v === undefined || (typeof v === "string" && STABLE_ID.test(v));
  });
}

const byteLength = (s: string): number => new TextEncoder().encode(s).length;

export function createSender(deps: SenderDeps): Sender {
  const cfg = deps.config;
  let queue: WireEvent[] = [];
  let sent = 0;
  let dropped = 0;
  let failures = 0;
  let stopped = false;
  let cancelTimer: (() => void) | null = null;
  let inflight: Promise<void> | null = null;

  const backoffMs = (): number => Math.min(cfg.backoffBaseMs * 2 ** (failures - 1), cfg.backoffMaxMs);

  const nextBatch = (): WireEvent[] => {
    const batch: WireEvent[] = [];
    let size = byteLength('{"events":[]}');
    while (queue.length > batch.length) {
      const ev = queue[batch.length];
      if (ev === undefined) break;
      const add = byteLength(JSON.stringify(ev)) + 1;
      if (batch.length >= cfg.maxBatch || (batch.length > 0 && size + add > cfg.maxBodyBytes)) break;
      if (batch.length === 0 && size + add > cfg.maxBodyBytes) {
        // 单条超限：永远发不出去，丢弃并计数。
        queue = queue.slice(1);
        dropped += 1;
        continue;
      }
      batch.push(ev);
      size += add;
    }
    return batch;
  };

  const arm = (ms: number, replace: boolean): void => {
    if (stopped || (cancelTimer !== null && !replace)) return;
    cancelTimer?.();
    cancelTimer = deps.setTimer(() => {
      cancelTimer = null;
      void flush();
    }, ms);
  };

  const sendOne = async (token: string): Promise<boolean> => {
    const batch = nextBatch();
    if (batch.length === 0) return false;
    queue = queue.slice(batch.length);
    try {
      const res = await deps.fetch(deps.url, {
        method: "POST",
        headers: { "Content-Type": "application/json", Authorization: `Bearer ${token}` },
        body: JSON.stringify({ events: batch }),
      });
      if (!res.ok) throw new Error(`telemetry upload status ${res.status}`);
      sent += batch.length;
      failures = 0;
      return true;
    } catch {
      // 失败丢弃并计数，不重发，不阻塞界面；之后按指数退避延后发送。
      dropped += batch.length;
      failures += 1;
      arm(backoffMs(), true);
      return false;
    }
  };

  const drain = async (): Promise<void> => {
    for (;;) {
      const token = deps.getToken();
      if (token === null || queue.length === 0) return;
      if (!(await sendOne(token))) return;
    }
  };

  function flush(): Promise<void> {
    inflight ??= drain().finally(() => {
      inflight = null;
    });
    return inflight;
  }

  return {
    emit(event) {
      if (stopped) return;
      const { name, ...fields } = event as { name: string } & Record<string, unknown>;
      if (!CLIENT_EVENT_NAMES.includes(name) || !acceptable(fields, deps.getToken())) {
        dropped += 1;
        return;
      }
      if (deps.random() >= (cfg.sampleRates[name] ?? 1)) return;
      queue.push({
        name,
        schema_version: SCHEMA_VERSION,
        occurred_at_ms: deps.now(),
        platform: deps.envelope.platform,
        device_tier: deps.envelope.deviceTier,
        input_type: deps.envelope.inputType,
        fields,
      });
      if (queue.length > cfg.queueLimit) {
        queue = queue.slice(queue.length - cfg.queueLimit);
        dropped += 1;
      }
      arm(failures > 0 ? backoffMs() : cfg.flushIntervalMs, false);
      if (queue.length >= cfg.maxBatch && failures === 0) void flush();
    },
    flush,
    stats: () => ({ sent, dropped, queued: queue.length }),
    stop() {
      stopped = true;
      cancelTimer?.();
      cancelTimer = null;
    },
  };
}
