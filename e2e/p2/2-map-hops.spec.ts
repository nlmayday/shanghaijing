// P2-C14：三图互跳各 10 次无资源泄漏。青丘外围 w01 ⇄ 山海城 town01 来回 10 次，再到黑水泽 w02 ⇄ 山海城来回 10 次
// （每次走进出口圈换图，落点都在对端出口旁 10 米内，data/config/world/portals.yaml 与各图 map.yaml 的落点）。
// 每轮记下画布数与 JS 堆（启动参数 --js-flags=--expose-gc，量之前先回收）：画布数不变，后几轮的堆不比前几轮持续上涨。
// 不需要 GM：新号走完教学后从营地出发，全程在安全区与出口之间走动。
import { expect, test, type Page } from "@playwright/test";
import { LOCAL_DIST_LAUNCH_ARGS, localDistDir, serveLocalDist } from "../tests/local-dist";
import { webBaseURL } from "../tests/targets";
import { enterFreshWorld, FRESH_HUD_ROLE } from "../tests/tutorial-run";
import { ensureAlive } from "../tests/world-entry";
import { position, walkLine, walkTo, type Pos } from "../p1/world";

test.use({
  baseURL: webBaseURL(),
  launchOptions: { args: [...(localDistDir() === null ? [] : LOCAL_DIST_LAUNCH_ARGS), "--js-flags=--expose-gc"] },
});
test.beforeEach(async ({ context }) => serveLocalDist(context));

const HOPS = 10;
/** 出口圈中心（各图 map.yaml 的 GATE 标记）：走到圈心就一定在圈里。 */
const W01_TO_TOWN: Pos = { x: 14, y: 38 };
const TOWN_TO_W01: Pos = { x: 150, y: 20 };
const TOWN_TO_W02: Pos = { x: 154, y: 84 };
const W02_TO_TOWN: Pos = { x: 98, y: 204 };
const MAP_NAME = { w01: "青丘外围", town01: "山海城", w02: "黑水泽" } as const;
type MapKey = keyof typeof MAP_NAME;
const SWITCH_TIMEOUT_MS = 30_000;
/** 堆允许的增长：后三轮的中位数不超过前三轮中位数的这么多倍（世界资源按图缓存，第一轮之后应持平）。 */
const HEAP_GROWTH_MAX = 1.3;

interface Sample {
  readonly hop: string;
  readonly canvases: number;
  readonly heapMb: number | null;
}

const mapName = (page: Page): Promise<string> => page.getByTestId("hud-map-name").innerText();

async function sample(page: Page, hop: string): Promise<Sample> {
  const s = await page.evaluate(() => {
    (window as unknown as { gc?: () => void }).gc?.();
    const mem = (performance as Performance & { memory?: { usedJSHeapSize: number } }).memory;
    return { canvases: document.querySelectorAll("canvas").length, heapMb: mem === undefined ? null : Math.round((mem.usedJSHeapSize / 1048576) * 10) / 10 };
  });
  return { hop, ...s };
}

/** 走进出口圈，等 HUD 上的地图名换成 to。 */
async function hop(page: Page, gate: Pos, to: MapKey): Promise<void> {
  const from = await mapName(page);
  await ensureAlive(page);
  const switched = async (): Promise<boolean> => (await mapName(page)) !== from;
  const walk = from === MAP_NAME.w01 ? walkTo : walkLine;
  await walk(page, gate, { arriveM: 1, timeoutMs: SWITCH_TIMEOUT_MS, onStep: switched }).catch(() => undefined);
  await expect.poll(() => mapName(page), { timeout: SWITCH_TIMEOUT_MS, message: `从 ${from} 走进出口 ${gate.x},${gate.y} 没换到 ${MAP_NAME[to]}，停在 ${JSON.stringify(await position(page))}` }).toBe(MAP_NAME[to]);
  await expect(page.getByTestId("hud-self").getByRole("progressbar", { name: "生命" })).toBeVisible({ timeout: SWITCH_TIMEOUT_MS });
  // 落点离出口圈约 10 米：先站稳，别带着上一段的按键再走回去。
  await page.waitForTimeout(800);
}

const median = (xs: readonly number[]): number => [...xs].sort((a, b) => a - b)[Math.floor(xs.length / 2)] ?? 0;

test("三图互跳各 10 次：画布数不变，JS 堆不持续上涨", async ({ page, request }) => {
  test.setTimeout(900_000);
  await page.setViewportSize({ width: 1280, height: 720 });
  await enterFreshWorld(page, request, FRESH_HUD_ROLE);
  await ensureAlive(page);
  expect(await mapName(page)).toBe(MAP_NAME.w01);
  const samples: Sample[] = [await sample(page, "start")];
  for (let i = 1; i <= HOPS; i += 1) {
    await hop(page, W01_TO_TOWN, "town01");
    await hop(page, TOWN_TO_W01, "w01");
    samples.push(await sample(page, `w01⇄town01 #${i}`));
  }
  await hop(page, W01_TO_TOWN, "town01");
  for (let i = 1; i <= HOPS; i += 1) {
    await hop(page, TOWN_TO_W02, "w02");
    await hop(page, W02_TO_TOWN, "town01");
    samples.push(await sample(page, `town01⇄w02 #${i}`));
  }
  console.log(`[hops] ${JSON.stringify(samples)}`);
  test.info().annotations.push({ type: "采样", description: JSON.stringify(samples) });
  const base = samples[1];
  for (const s of samples.slice(1)) expect(s.canvases, `${s.hop} 的画布数`).toBe(base?.canvases);
  // 每段（w01⇄town01、town01⇄w02）各自比：前三轮与后三轮的堆中位数。两段的图不同，资源量不同，不跨段比。
  for (const phase of ["w01⇄town01", "town01⇄w02"]) {
    const heaps = samples.filter((s) => s.hop.startsWith(phase)).map((s) => s.heapMb).filter((h): h is number => h !== null);
    if (heaps.length < 6) continue;
    const early = median(heaps.slice(0, 3));
    const late = median(heaps.slice(-3));
    expect(late, `${phase}：JS 堆前三轮中位 ${early} MB，后三轮 ${late} MB`).toBeLessThanOrEqual(early * HEAP_GROWTH_MAX);
  }
});
