// 登录页动态氛围的性能验收（开发预览页 #/dev/screens?s=login，1280×720，采样 5 秒）。
// 量法：
//  - 帧间隔：页面里用 requestAnimationFrame 记每帧时间戳，取相邻差的 p95（要求 ≤ 17.5 毫秒，即稳在 60 帧）。
//  - 每帧脚本耗时：用 CDP 的 Performance.getMetrics 取 ScriptDuration（主线程累计脚本执行秒数）在采样前后的差，
//    除以采样期间的帧数；它包含测试自己的 rAF 回调，所以是偏高的上界（要求平均 ≤ 1 毫秒）。
//  - 动画元素数：document.getAnimations() 里正在跑的 CSS 动画所属的不同元素个数（要求 ≤ 60）。
// 目标地址同其他玩家网页用例：SHJ_WEB_URL，或 SHJ_DEV_HOST 加玩家网页端口；要求是开发构建（有 #/dev/screens 路由）。
import { expect, test } from "@playwright/test";
import { webBaseURL } from "./targets";

test.use({ baseURL: webBaseURL(), viewport: { width: 1280, height: 720 } });

const SAMPLE_MS = 5000;
const FRAME_P95_MAX_MS = 17.5;
const SCRIPT_PER_FRAME_MAX_MS = 1;
const ANIMATED_ELEMENTS_MAX = 60;

function percentile(sorted: readonly number[], p: number): number {
  return sorted[Math.min(sorted.length - 1, Math.ceil(sorted.length * p) - 1)] ?? 0;
}

async function scriptSeconds(cdp: { send: (m: "Performance.getMetrics") => Promise<{ metrics: { name: string; value: number }[] }> }): Promise<number> {
  const { metrics } = await cdp.send("Performance.getMetrics");
  return metrics.find((m) => m.name === "ScriptDuration")?.value ?? 0;
}

test("登录页动效：帧间隔 p95、每帧脚本耗时、动画元素数都在预算内", async ({ page }) => {
  test.setTimeout(60_000);
  await page.goto("/#/dev/screens?s=login");
  await page.reload();
  await expect(page.locator('[data-screen="UI-ACC-002"]')).toBeVisible({ timeout: 20_000 });
  await expect(page.locator(".amb")).toBeAttached();
  await page.waitForTimeout(1500);

  const cdp = await page.context().newCDPSession(page);
  await cdp.send("Performance.enable");
  const before = await scriptSeconds(cdp);
  const frames = await page.evaluate(
    (ms) =>
      new Promise<number[]>((resolve) => {
        const stamps: number[] = [];
        const start = performance.now();
        const tick = (t: number): void => {
          stamps.push(t);
          if (t - start < ms) requestAnimationFrame(tick);
          else resolve(stamps);
        };
        requestAnimationFrame(tick);
      }),
    SAMPLE_MS,
  );
  const after = await scriptSeconds(cdp);

  const gaps = frames.slice(1).map((t, i) => t - (frames[i] ?? t));
  const p95 = percentile([...gaps].sort((a, b) => a - b), 0.95);
  const scriptPerFrameMs = ((after - before) * 1000) / gaps.length;
  const animated = await page.evaluate(() => new Set(document.getAnimations().filter((a) => a.playState === "running").map((a) => (a.effect as KeyframeEffect | null)?.target)).size);

  console.log(`氛围性能：帧数 ${gaps.length}，帧间隔 p95 ${p95.toFixed(2)} ms，每帧脚本 ${scriptPerFrameMs.toFixed(3)} ms，动画元素 ${animated}`);
  expect(gaps.length, "采样期间的帧数").toBeGreaterThan(200);
  expect(p95, "帧间隔 p95（毫秒）").toBeLessThanOrEqual(FRAME_P95_MAX_MS);
  expect(scriptPerFrameMs, "每帧脚本耗时平均（毫秒）").toBeLessThanOrEqual(SCRIPT_PER_FRAME_MAX_MS);
  expect(animated, "正在动的动画元素数").toBeLessThanOrEqual(ANIMATED_ELEMENTS_MAX);
});
