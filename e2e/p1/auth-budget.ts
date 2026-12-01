// 认证请求的节流（总指挥裁决①，ACCOUNT-AUTH-RATE-V1）：不加任何绕过限流的开关，只让脚本自己守规矩。
// 设备维度每分钟 10 次、IP 维度登录加注册每分钟 30 次：脚本在发起登录前等到“最近一分钟”的计数留出余量。
// 计数记在固定账号文件旁边（auth-log.json，不进 git），跨用例文件与连续几次运行都算在一起；没设账号文件时只记在内存。
import { existsSync, mkdirSync, readFileSync, writeFileSync } from "node:fs";
import { dirname, join } from "node:path";
import type { BrowserContext } from "@playwright/test";

const WINDOW_MS = 60_000;
/** 设备每分钟 10 次，留 2 次余量。 */
const DEVICE_BUDGET = 8;
/** IP 每分钟 30 次（登录加注册），留 5 次给同一台机器上别的用例与人工操作。 */
const IP_BUDGET = 25;
const SLACK_MS = 500;
/** 计为认证请求的账号接口。顶号确认是否计入设备维度没有写明，按计入算（保守）。 */
const AUTH_PATH = /\/shj\.v1\.AccountService\/(Login|Register|ConfirmTakeover)$/;

interface Hit {
  readonly device: string;
  readonly at: number;
}

const ACCOUNTS_FILE = process.env["SHJ_E2E_ACCOUNTS"] ?? "";
const LOG_FILE = ACCOUNTS_FILE === "" ? "" : join(dirname(ACCOUNTS_FILE), "auth-log.json");
let memory: readonly Hit[] = [];

function recent(hits: readonly Hit[], now: number): readonly Hit[] {
  return hits.filter((h) => now - h.at < WINDOW_MS);
}

function load(): readonly Hit[] {
  if (LOG_FILE === "" || !existsSync(LOG_FILE)) return memory;
  try {
    return JSON.parse(readFileSync(LOG_FILE, "utf8")) as Hit[];
  } catch {
    return memory;
  }
}

function save(hits: readonly Hit[]): void {
  memory = hits;
  if (LOG_FILE === "") return;
  mkdirSync(dirname(LOG_FILE), { recursive: true });
  writeFileSync(LOG_FILE, `${JSON.stringify(hits)}\n`, { mode: 0o600 });
}

/** 记下 n 次认证请求（浏览器里的请求由 watchAuth 自动记；接口直调的由调用方记）。 */
export function recordAuth(device: string, n = 1): void {
  const now = Date.now();
  save([...recent(load(), now), ...Array.from({ length: n }, () => ({ device, at: now }))]);
}

/** 需要再等多久，才能在设备 device 上再发 n 次认证请求而不超过余量。 */
function waitNeeded(device: string, n: number, now: number): number {
  const hits = recent(load(), now);
  const mine = hits.filter((h) => h.device === device);
  const waitFor = (list: readonly Hit[], budget: number): number => {
    const over = list.length + n - budget;
    if (over <= 0) return 0;
    const oldest = list[over - 1];
    return oldest === undefined ? 0 : oldest.at + WINDOW_MS - now + SLACK_MS;
  };
  return Math.max(waitFor(mine, DEVICE_BUDGET), waitFor(hits, IP_BUDGET));
}

/** 等到设备 device 与本机 IP 都能再发 n 次认证请求。 */
export async function waitAuthBudget(device: string, n: number): Promise<void> {
  for (;;) {
    const ms = waitNeeded(device, n, Date.now());
    if (ms <= 0) return;
    await new Promise((resolve) => setTimeout(resolve, ms));
  }
}

/** 浏览器上下文里发出的每次登录、注册、顶号确认都记到设备 device 名下。 */
export function watchAuth(context: BrowserContext, device: string): void {
  context.on("request", (req) => {
    if (req.method() === "POST" && AUTH_PATH.test(new URL(req.url()).pathname)) recordAuth(device);
  });
}
