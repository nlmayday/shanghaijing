// 开发练功点（用户试玩：进图马上能找到怪）：真实角色进 w01，走到营地东边约 10 米的练功点
// （地图源 sp_qh_train，只在 dev/test 加载），选中怪物普攻，目标血条下降（画面上有伤害数字）时
// 在 1920×1080 与 1280×720 各截一张图到 reports/e2e/（截图时收起调试面板）。账号见 accounts.ts 的“train”。
import { expect, test, type APIRequestContext, type Page } from "@playwright/test";
import { enterWorld as enterAs, ensureAlive, ensureCharacter as ensureFor } from "./world-entry";
import { shot, VIEWPORTS } from "./shots";
import { webBaseURL } from "./targets";

test.use({ baseURL: webBaseURL() });

const TRAIN = "train";
const ensureCharacter = (request: APIRequestContext): Promise<void> => ensureFor(request, TRAIN);
const enterWorld = (page: Page, request: APIRequestContext): Promise<void> => enterAs(page, request, TRAIN, { openDebug: true });
/** 练功点圆心（米）：与 data/maps/w01/map.yaml 的 sp_qh_train 一致；到 3 米内算到达。 */
const SPOT = { x: 56, y: 28 } as const;
const ARRIVE_M = 3;
/** 练功点半径 3 米加怪物活动范围（回巢半径 8 米）。 */
const NEAR_SPOT_M = 11;
const STEER_MS = 400;
const WALK_TIMEOUT_MS = 40_000;
/** 打出一次伤害的时限：含倒下后复活、走回练功点的时间。 */
const FIGHT_TIMEOUT_MS = 60_000;

interface Pos {
  readonly x: number;
  readonly y: number;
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
    // 练功点有三只狐灵，站着打木桩会被围殴倒下（2026-12-02 开发机）：倒下就复活、走回练功点再打。
    if ((await page.getByTestId("hud-self").getAttribute("data-alive")) === "false") {
      await ensureAlive(page);
      await walkToSpot(page);
    }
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

/** 截验收图时收起调试面板（坐标靠它读，截完再打开）。 */
async function shotWithoutDebug(page: Page, name: string): Promise<void> {
  await page.keyboard.press("Control+Backquote");
  await expect(page.getByTestId("world-debug")).toBeHidden();
  await shot(page, name);
  await page.keyboard.press("Control+Backquote");
  await expect(page.getByTestId("world-debug")).toBeVisible();
}

test("练功点打怪：1920×1080 与 1280×720 各一张有伤害数字的截图（草地、泥路、营地边缘石板）", async ({ page, request }) => {
  test.setTimeout(240_000);
  await ensureCharacter(request);
  await page.setViewportSize(VIEWPORTS[0].size);
  await enterWorld(page, request);
  await walkToSpot(page);
  for (const vp of VIEWPORTS) {
    await page.setViewportSize(vp.size);
    await landHit(page);
    // 打的是练功点的怪：命中时角色仍在练功点旁，而不是追到远处的普通刷怪带。坐标在收起调试面板前读。
    const p = await position(page);
    await shotWithoutDebug(page, `training-${vp.tag}`);
    expect(Math.hypot(SPOT.x - p.x, SPOT.y - p.y), `命中时角色在 ${p.x}, ${p.y}`).toBeLessThanOrEqual(NEAR_SPOT_M);
  }
});
