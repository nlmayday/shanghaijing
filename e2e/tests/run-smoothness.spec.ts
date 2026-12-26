// 跑动平滑度测量（总指挥 2026-12-02，用户试玩意见“跑动卡顿”）：进世界后按住方向键跑 8 秒，
// 在页面里逐帧记下帧间隔与本地预测位置，统计帧时间分布、每帧位移的均匀程度、倒退与跳变次数，以及期间的位置纠正。
// 可用 SHJ_RUN_LATENCY_MS 给 WebSocket 加单向延迟（经 CDP 网络模拟），复现 125 毫秒延迟下的表现。
// 结果打印成一行 JSON，并写到 reports/e2e/run-smoothness-<尺寸>.json（不进 git）。
import { expect, test, type Page } from "@playwright/test";
import { mkdirSync, writeFileSync } from "node:fs";
import { SHOT_DIR, VIEWPORTS } from "./shots";
import { LOCAL_DIST_LAUNCH_ARGS, localDistDir, serveLocalDist } from "./local-dist";
import { webBaseURL } from "./targets";
import { enterFreshWorld, FRESH_HUD_ROLE } from "./tutorial-run";

test.use({ baseURL: webBaseURL(), ...(localDistDir() === null ? {} : { launchOptions: { args: [...LOCAL_DIST_LAUNCH_ARGS] } }) });
// 还没部署的前端改动用本机构建（SHJ_LOCAL_DIST），新号走教学要读带 tutorial() 的调试对象。
test.beforeEach(async ({ context }) => serveLocalDist(context));

// 每次运行新注册、走完教学的号（总指挥 2026-12-26）：共用号“wire”停在教学第 1 步（没有目标框、小地图），又站在怪堆旁会被打死。
const ROLE = FRESH_HUD_ROLE;
const RUN_MS = 8_000;
const WARMUP_MS = 600;

interface Sample {
  readonly t: number;
  readonly x: number;
  readonly y: number;
}

interface Corr {
  readonly reason: string;
  readonly errorM: number;
  readonly action: string;
}

/** 在页面里按 requestAnimationFrame 逐帧采样本地预测位置，直到 stop() 被调用。 */
async function startSampler(page: Page): Promise<void> {
  await page.evaluate(() => {
    const w = window as unknown as { __runSamples: Sample[]; __runStop: boolean; __shjDebug?: { predicted(): { x: number; y: number } | null } };
    w.__runSamples = [];
    w.__runStop = false;
    const step = (t: number): void => {
      const p = w.__shjDebug?.predicted() ?? null;
      if (p !== null) w.__runSamples.push({ t, x: p.x, y: p.y });
      if (!w.__runStop) requestAnimationFrame(step);
    };
    requestAnimationFrame(step);
  });
}

async function stopSampler(page: Page): Promise<Sample[]> {
  return page.evaluate(() => {
    const w = window as unknown as { __runSamples: Sample[]; __runStop: boolean };
    w.__runStop = true;
    return w.__runSamples;
  });
}

const pct = (sorted: readonly number[], p: number): number => sorted[Math.min(sorted.length - 1, Math.floor((sorted.length - 1) * p))] ?? 0;
const round = (n: number, d = 2): number => Math.round(n * 10 ** d) / 10 ** d;

/** 帧时间分布与每帧位移统计：位移按“该帧应走的距离”（中位速度 × 帧间隔）归一，偏离越大越抖。 */
export function analyse(samples: readonly Sample[]): Record<string, number> {
  const dts: number[] = [];
  const speeds: number[] = [];
  for (let i = 1; i < samples.length; i += 1) {
    const a = samples[i - 1] as Sample;
    const b = samples[i] as Sample;
    const dt = b.t - a.t;
    if (dt <= 0) continue;
    dts.push(dt);
    speeds.push(Math.hypot(b.x - a.x, b.y - a.y) / (dt / 1000));
  }
  const sortedDt = [...dts].sort((p, q) => p - q);
  const sortedSpeed = [...speeds].sort((p, q) => p - q);
  const median = pct(sortedSpeed, 0.5);
  const ratios = speeds.map((s) => (median > 0 ? s / median : 0));
  const first = samples[0] as Sample;
  const last = samples.at(-1) as Sample;
  const dir = { x: last.x - first.x, y: last.y - first.y };
  const len = Math.hypot(dir.x, dir.y) || 1;
  let backward = 0;
  for (let i = 1; i < samples.length; i += 1) {
    const a = samples[i - 1] as Sample;
    const b = samples[i] as Sample;
    if (((b.x - a.x) * dir.x + (b.y - a.y) * dir.y) / len < -0.001) backward += 1;
  }
  return {
    frames: dts.length,
    fps: round(1000 / (dts.reduce((s, d) => s + d, 0) / Math.max(1, dts.length)), 1),
    dtP50: round(pct(sortedDt, 0.5)),
    dtP95: round(pct(sortedDt, 0.95)),
    dtP99: round(pct(sortedDt, 0.99)),
    dtMax: round(sortedDt.at(-1) ?? 0),
    framesOver25ms: dts.filter((d) => d > 25).length,
    speedMedianMps: round(median),
    /** 每帧速度相对中位数偏离超过 30% 的帧数（肉眼可见的忽快忽慢）。 */
    unevenFrames: ratios.filter((r) => Math.abs(r - 1) > 0.3).length,
    /** 每帧速度相对中位数的标准差（0 = 完全匀速）。 */
    speedStdRatio: round(Math.sqrt(ratios.reduce((s, r) => s + (r - 1) ** 2, 0) / Math.max(1, ratios.length)), 3),
    backwardFrames: backward,
    jumpFrames: ratios.filter((r) => r > 3).length,
    distanceM: round(len),
  };
}

for (const vp of VIEWPORTS) {
  test(`跑动平滑度：按住方向键跑 8 秒（${vp.tag}）`, async ({ page, request }) => {
    test.setTimeout(120_000);
    await page.setViewportSize(vp.size);
    const latency = Number(process.env["SHJ_RUN_LATENCY_MS"] ?? "0");
    if (latency > 0) {
      const cdp = await page.context().newCDPSession(page);
      await cdp.send("Network.enable");
      await cdp.send("Network.emulateNetworkConditions", { offline: false, latency, downloadThroughput: -1, uploadThroughput: -1 });
    }
    await enterFreshWorld(page, request, ROLE);
    await expect.poll(() => page.evaluate(() => (window as unknown as { __shjDebug?: unknown }).__shjDebug !== undefined)).toBe(true);
    const before = await page.evaluate(() => (window as unknown as { __shjDebug: { corrections(): Corr[] } }).__shjDebug.corrections().length);
    // 先往练功点方向跑，再原路跑回来，两段都采样。
    const legs: Record<string, number>[] = [];
    for (const keys of [["KeyD"], ["KeyA"]]) {
      for (const k of keys) await page.keyboard.down(k);
      await page.waitForTimeout(WARMUP_MS);
      await startSampler(page);
      await page.waitForTimeout(RUN_MS / 2);
      const samples = await stopSampler(page);
      for (const k of keys) await page.keyboard.up(k);
      await page.waitForTimeout(400);
      legs.push(analyse(samples));
      if (process.env["SHJ_RUN_DUMP"]) {
        const steps = samples.slice(1).map((b, i) => ({ dt: round(b.t - (samples[i] as Sample).t), d: round(Math.hypot(b.x - (samples[i] as Sample).x, b.y - (samples[i] as Sample).y) * 1000, 1) }));
        console.log(`逐帧 ${JSON.stringify(steps.slice(0, 80))}`);
      }
    }
    const corrections = await page.evaluate((n) => (window as unknown as { __shjDebug: { corrections(): Corr[] } }).__shjDebug.corrections().slice(n), before);
    const net = await page.evaluate(() => (window as unknown as { __shjDebug: { net(): string } }).__shjDebug.net());
    const report = { viewport: vp.tag, latencyMs: latency, net, legs, corrections };
    console.log(`跑动测量 ${JSON.stringify(report)}`);
    mkdirSync(SHOT_DIR, { recursive: true });
    writeFileSync(`${SHOT_DIR}run-smoothness-${vp.tag}${latency > 0 ? `-lat${latency}` : ""}.json`, JSON.stringify(report, null, 2));
    expect(legs.every((l) => (l["frames"] ?? 0) > 0), "采到了帧").toBe(true);
  });
}
