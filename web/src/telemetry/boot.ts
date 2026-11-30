// 埋点上报的接线（懒加载分包，不进首屏与登录前分包）：取环境信封、建发送器、把界面事件缓冲接过来。
import config from "./telemetry-config.json";
import { createSender, type Envelope, type Sender } from "./sender";
import type { UiEvent, UiTelemetry } from "./ui-events";

export interface EnvProbe {
  readonly coarsePointer: boolean;
  readonly narrowScreen: boolean;
  readonly deviceMemoryGb: number | null;
  readonly cores: number | null;
}

const LOW_MEMORY_GB = 2;
const LOW_CORES = 2;
const HIGH_MEMORY_GB = 8;
const HIGH_CORES = 8;

function tierOf(memory: number | null, cores: number | null): Envelope["deviceTier"] {
  if ((memory !== null && memory <= LOW_MEMORY_GB) || (cores !== null && cores <= LOW_CORES)) return "LOW";
  if (memory !== null && cores !== null && memory >= HIGH_MEMORY_GB && cores >= HIGH_CORES) return "HIGH";
  return "MID";
}

/** 信封里客户端能填的部分：平台、设备档位、输入方式（会话与构建由服务端从令牌得到）。 */
export function detectEnvelope(env: EnvProbe): Envelope {
  return {
    platform: env.coarsePointer && env.narrowScreen ? "WEB_MOBILE" : "WEB_PC",
    deviceTier: tierOf(env.deviceMemoryGb, env.cores),
    inputType: env.coarsePointer ? "TOUCH" : "KEYBOARD_MOUSE",
  };
}

export interface ForwardSource extends UiTelemetry {
  readonly recent: () => readonly UiEvent[];
  readonly subscribe: (listener: (event: UiEvent) => void) => () => void;
}

/** 先补发缓冲里已有的事件（登录前产生的），再转发之后的。返回取消函数。 */
export function forwardEvents(source: ForwardSource, sender: Pick<Sender, "emit">): () => void {
  for (const e of source.recent()) sender.emit(e);
  return source.subscribe((e) => sender.emit(e));
}

export interface StartOptions {
  readonly baseUrl: string;
  readonly getToken: () => string | null;
}

let uploader: Sender | null = null;

function browserProbe(): EnvProbe {
  const nav = navigator as Navigator & { readonly deviceMemory?: number };
  return {
    coarsePointer: window.matchMedia("(pointer: coarse)").matches,
    narrowScreen: Math.min(window.innerWidth, window.innerHeight) < 600,
    deviceMemoryGb: nav.deviceMemory ?? null,
    cores: nav.hardwareConcurrency > 0 ? nav.hardwareConcurrency : null,
  };
}

/** 进程内只建一次；重复调用返回同一个发送器。 */
export function startClientTelemetry(opts: StartOptions): Sender {
  if (uploader !== null) return uploader;
  uploader = createSender({
    url: `${opts.baseUrl}/telemetry/v1/client-events`,
    getToken: opts.getToken,
    fetch: (input, init) => fetch(input, init),
    now: () => Date.now(),
    random: () => Math.random(),
    setTimer: (fn, ms) => {
      const id = window.setTimeout(fn, ms);
      return () => window.clearTimeout(id);
    },
    envelope: detectEnvelope(browserProbe()),
    config: { ...config },
  });
  return uploader;
}

/** 已启动的发送器；账号会话还没建立时为 null（事件只留在本地缓冲）。 */
export function activeUploader(): Sender | null {
  return uploader;
}

export const PERF_INTERVAL_MS: number = config.perfIntervalMs;
