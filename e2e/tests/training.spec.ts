// 开发练功点（用户试玩：进图马上能找到怪）：真实角色进 w01，走到营地东边约 10 米的练功点
// （地图源 sp_qh_train，只在 dev/test 加载），选中怪物普攻，目标血条下降（画面上有伤害数字）时
// 在 844×390 与 1280×720 各截一张图到 reports/e2e/。账号见 accounts.ts 的“train”。
import { expect, test, type APIRequestContext, type Page } from "@playwright/test";
import { account, apiToken, call, randomHanName } from "./accounts";
import { shot, VIEWPORTS } from "./shots";
import { webBaseURL } from "./targets";

test.use({ baseURL: webBaseURL() });

const TRAIN = "train";
/** 练功点圆心（米）：与 data/maps/w01/map.yaml 的 sp_qh_train 一致；到 3 米内算到达。 */
const SPOT = { x: 56, y: 28 } as const;
const ARRIVE_M = 3;
/** 练功点半径 3 米加怪物活动范围（回巢半径 8 米）。 */
const NEAR_SPOT_M = 11;
const STEER_MS = 400;
const WALK_TIMEOUT_MS = 40_000;
const FIGHT_TIMEOUT_MS = 20_000;

interface Pos {
  readonly x: number;
  readonly y: number;
}

async function ensureCharacter(request: APIRequestContext): Promise<void> {
  const token = await apiToken(request, TRAIN);
  const list = await call(request, "ListCharacters", {}, token);
  if (Array.isArray(list.json["characters"]) && list.json["characters"].length > 0) return;
  const r = await call(request, "CreateCharacter", { requestId: `e2e-train-${Date.now()}`, name: randomHanName(), classId: "qmj", appearance: { presetId: "default" } }, token);
  expect(r.status, `建角失败：${JSON.stringify(r.json)}`).toBe(200);
}

async function enterWorld(page: Page, request: APIRequestContext): Promise<void> {
  const c = await account(request, TRAIN);
  await page.goto("/");
  await page.getByLabel("账号名").fill(c.accountName);
  await page.getByLabel("密码", { exact: true }).fill(c.password);
  await page.getByRole("button", { name: "进入游戏" }).click();
  const takeover = page.getByRole("button", { name: "确认顶号" });
  const roster = page.locator('[data-screen="UI-ROLE-001"]');
  await expect(takeover.or(roster)).toBeVisible();
  if (await takeover.isVisible()) await takeover.click();
  await page.getByRole("button", { name: "进入世界" }).first().click();
  await expect(page.getByTestId("hud")).toBeVisible({ timeout: 30_000 });
  await page.keyboard.press("Control+Backquote");
  await expect(page.getByTestId("world-debug")).toBeVisible();
}

async function position(page: Page): Promise<Pos> {
  const debug = page.getByTestId("world-debug");
  return { x: Number(await debug.getAttribute("data-x")), y: Number(await debug.getAttribute("data-y")) };
}

/** 键盘是屏幕方向：2:1 等距投影下屏幕向右是 x − y 增大，屏幕向上是 x + y 增大。 */
function keysToward(from: Pos): string[] {
  const dx = SPOT.x - from.x;
  const dy = SPOT.y - from.y;
  const sx = dx - dy;
  const sy = -(dx + dy);
  const keys: string[] = [];
  if (Math.abs(sx) > 1) keys.push(sx > 0 ? "KeyD" : "KeyA");
  if (Math.abs(sy) > 1) keys.push(sy > 0 ? "KeyS" : "KeyW");
  return keys;
}

async function walkToSpot(page: Page): Promise<void> {
  const deadline = Date.now() + WALK_TIMEOUT_MS;
  for (;;) {
    const p = await position(page);
    if (Math.hypot(SPOT.x - p.x, SPOT.y - p.y) <= ARRIVE_M) return;
    if (Date.now() > deadline) throw new Error(`没走到练功点：停在 ${p.x}, ${p.y}`);
    const keys = keysToward(p);
    for (const k of keys) await page.keyboard.down(k);
    await page.waitForTimeout(STEER_MS);
    for (const k of keys) await page.keyboard.up(k);
  }
}

async function targetHp(page: Page): Promise<number | null> {
  const bar = page.getByTestId("hud-target").getByRole("progressbar").first();
  if ((await bar.count()) === 0) return null;
  return Number(await bar.getAttribute("aria-valuenow"));
}

/** 切目标并普攻，直到目标血条下降（刚有一次命中，伤害数字正在画面上）。 */
async function landHit(page: Page): Promise<void> {
  const deadline = Date.now() + FIGHT_TIMEOUT_MS;
  while (Date.now() < deadline) {
    if ((await targetHp(page)) === null) await page.getByTestId("hud-slot-target-cycle").getByRole("button").click();
    const before = await targetHp(page);
    await page.keyboard.press("Space");
    for (let i = 0; i < 10; i++) {
      await page.waitForTimeout(150);
      const now = await targetHp(page);
      if (before !== null && now !== null && now < before) return;
    }
    await page.getByTestId("hud-slot-target-cycle").getByRole("button").click();
  }
  throw new Error("练功点没打出伤害：附近没有可攻击的怪");
}

test("练功点打怪：844×390 与 1280×720 各一张有伤害数字的截图", async ({ page, request }) => {
  test.setTimeout(120_000);
  await ensureCharacter(request);
  await page.setViewportSize(VIEWPORTS[0].size);
  await enterWorld(page, request);
  await walkToSpot(page);
  for (const vp of VIEWPORTS) {
    await page.setViewportSize(vp.size);
    await landHit(page);
    await shot(page, `training-${vp.tag}`);
    // 打的是练功点的怪：命中时角色仍在练功点旁，而不是追到远处的普通刷怪带。
    const p = await position(page);
    expect(Math.hypot(SPOT.x - p.x, SPOT.y - p.y), `命中时角色在 ${p.x}, ${p.y}`).toBeLessThanOrEqual(NEAR_SPOT_M);
  }
});
