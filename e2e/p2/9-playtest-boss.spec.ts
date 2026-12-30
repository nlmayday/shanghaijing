// P2-C16 试玩清单第 14 步：甲乙两人打九尾狐王（m108），看阶段提示与贡献资格。
// GM 准备：两个测试号设到炼气圆满、开无敌，传送到离妖王场地很远的空地，在那里 GM 刷一只狐王（不进刷怪组、掉落一律带测试标记，ISS-411）。
// 不碰自然刷新的狐王（总指挥 2026-12-31：开发机共享，用户的号可能在打它；打掉它会抢走真实首领、污染击杀与重生统计），
// 所以刷在它的仇恨与可见范围之外，场上有没有自然狐王都照跑。甲打满（达标），乙只打一下就停手（未达标，写明还差多少）；
// 门槛读配置，不写死。GM 命令只对两个测试号和刷出来的这只怪；收尾用 DespawnEntity 删掉没打死的那只。
import { expect, test, type Browser, type Page } from "@playwright/test";
import { webBaseURL } from "../tests/targets";
import { entities, pickMonster, position, walkTo, type Pos } from "../p1/world";
import { circle } from "../p1/map-data";
import { despawn, GM_KEY_MISSING, hasGmKey, inspectByName, instanceOf, setInvincible, setNode, spawnMonster, teleport, weakenSpawned } from "./gm";
import { bossContributionMinBps } from "./realm-config";
import { enterAsTester, JIA, YI, type Tester } from "./testers";

test.describe.configure({ mode: "serial" });

const MAP = "w01";
const BOSS = "m108";
/** 自然狐王的场地（boss_qh，sc_boss_qh_a 在中心）。 */
const ARENA = circle(MAP, "spawn_circles", "sc_boss_qh_a");
/**
 * GM 刷狐王的空地：西北 (35,155)。离妖王场地约 155 米，大于自然狐王回巢半径 49 米加可见半径 44 米；离草谷、狐火林、
 * 古祠刷怪带的边与稀有巡线都在 50 米以上，附近没有阻挡（w01 map.yaml）。
 */
const FIELD: Pos = { x: 35, y: 155 };
/** 与自然狐王场地至少隔这么远（米）：回巢 49 + 可见 44。 */
const MIN_FROM_ARENA_M = 93;
const NODE_FULL = 4;
/** 两人站在场地中心西边，离狐王几米。 */
const JIA_AT: Pos = { x: FIELD.x - 5, y: FIELD.y };
const YI_AT: Pos = { x: FIELD.x - 7, y: FIELD.y + 2 };
/** 乙打完一下退到这里（离狐王够远，不再吃招）。 */
const YI_RETREAT: Pos = { x: FIELD.x - 20, y: FIELD.y };
const FIGHT_MS = 900_000;
const FINISH_MS = 120_000;
const UI_MS = 15_000;
const POLL_MS = 200;
/** 甲先把狐王打到剩一半（万分比）乙再出手：乙几下的伤害相对甲打掉的一半生命很小，份额才稳定低于门槛。 */
const YI_JOIN_BELOW_BPS = 5_000;
const FULL_BPS = 10_000;
/** DespawnEntity 删不掉时，把没打死的狐王压到这么低再打死。 */
const WEAKEN = { HP_MAX: 1_000, DEF: 0 } as const;

interface Side {
  readonly tester: Tester;
  readonly at: Pos;
  page: Page;
  characterId: string;
}
const jia: Side = { tester: JIA, at: JIA_AT, page: undefined as unknown as Page, characterId: "" };
const yi: Side = { tester: YI, at: YI_AT, page: undefined as unknown as Page, characterId: "" };
let bossId = "";
/** 狐王是不是 GM 刷的：只有 GM 刷的才能在收尾删掉或改属性。 */
let spawned = false;

async function open(browser: Browser, side: Side): Promise<void> {
  const ctx = await browser.newContext({ baseURL: webBaseURL(), viewport: { width: 1920, height: 1080 } });
  side.page = await ctx.newPage();
  await enterAsTester(side.page, side.tester);
}

const boss = async (page: Page) => (await entities(page)).find((e) => e.id === bossId);
const phaseOf = async (page: Page): Promise<{ index: number; count: number } | null> => {
  const m = /(\d+)\s*\/\s*(\d+)/u.exec((await page.getByTestId("hud-boss-phase").textContent({ timeout: 500 }).catch(() => "")) ?? "");
  return m === null ? null : { index: Number(m[1]), count: Number(m[2]) };
};
const pct = (bps: number): string => (Math.floor(bps / 10) / 10).toFixed(1);

test.beforeAll(async ({ browser, request }) => {
  test.skip(!hasGmKey(), GM_KEY_MISSING);
  test.setTimeout(240_000);
  for (const side of [jia, yi]) {
    const c = await inspectByName(request, side.tester.name);
    side.characterId = c.characterId;
    await setNode(request, side.characterId, NODE_FULL);
  }
  await open(browser, jia);
  await open(browser, yi);
  for (const side of [jia, yi]) {
    await setInvincible(request, side.characterId, true);
    await teleport(request, side.characterId, instanceOf(MAP), side.at);
  }
});

test.afterAll(async ({ request }) => {
  if (!hasGmKey()) return;
  // 收尾先用 DespawnEntity 删掉没打死的狐王（ISS-411，不结算、不掉落）；删不掉才压低属性把它打死。每一步打一行日志，后端从列表输出直接核对。
  const log = (line: string): void => { process.stdout.write(`[第 14 步收尾] ${line}\n`); };
  const aliveAtEnd = spawned && (await boss(jia.page))?.alive === true;
  log(spawned ? `GM 刷的狐王 ${bossId} 收尾时${aliveAtEnd ? "还活着" : "已被打死"}` : "没有刷出狐王");
  if (aliveAtEnd) {
    const status = (await despawn(request, instanceOf(MAP), bossId)).status;
    log(`DespawnEntity ${bossId} → HTTP ${status}`);
    if (status === 200) spawned = false;
  }
  if (spawned && (await boss(jia.page))?.alive === true) {
    await weakenSpawned(request, instanceOf(MAP), bossId, WEAKEN).catch(() => undefined);
    const end = Date.now() + FINISH_MS;
    while (Date.now() < end && (await boss(jia.page))?.alive === true) {
      await pickMonster(jia.page, bossId).catch(() => undefined);
      await jia.page.keyboard.press("Space");
      await jia.page.waitForTimeout(1_000);
    }
    log(`删不掉，压低属性后${(await boss(jia.page))?.alive === true ? "仍未打死" : "已打死"}`);
  }
  for (const side of [jia, yi]) {
    const ok = await setInvincible(request, side.characterId, false).then(() => true, () => false);
    log(`关闭无敌 ${side === jia ? "验收甲" : "验收乙"} → ${ok ? "成功" : "失败"}`);
  }
  await jia.page?.context().close();
  await yi.page?.context().close();
});

test("14 甲乙打九尾狐王：首领条阶段切换（70%、35%）有提示；甲达标，乙只打一下未达标并写明还差多少", async ({ request }) => {
  test.setTimeout(FIGHT_MS + 300_000);
  await expect.poll(async () => position(jia.page).then((p) => Math.hypot(p.x - JIA_AT.x, p.y - JIA_AT.y)), { timeout: UI_MS, message: "甲传送到场地旁" }).toBeLessThan(2);
  await jia.page.waitForTimeout(2_000);
  expect(Math.hypot(FIELD.x - ARENA.x, FIELD.y - ARENA.y), "刷怪空地在自然狐王的仇恨与可见范围之外").toBeGreaterThan(MIN_FROM_ARENA_M);
  const natural = (await entities(jia.page)).find((e) => e.kind === "monster" && e.templateId === BOSS && e.alive);
  expect(natural, "空地附近看不到自然狐王（不碰它）").toBeUndefined();
  [bossId = ""] = await spawnMonster(request, instanceOf(MAP), BOSS, FIELD);
  spawned = true;
  expect(bossId, "刷出狐王").not.toBe("");
  await expect.poll(async () => (await boss(jia.page))?.alive ?? false, { timeout: UI_MS, message: "甲视野里有狐王" }).toBe(true);

  await pickMonster(jia.page, bossId);
  await jia.page.keyboard.press("Space");
  await expect(jia.page.getByTestId("hud-boss"), "妖王战时上方是首领条").toBeVisible({ timeout: UI_MS });
  await expect(jia.page.getByTestId("hud-boss-mark"), "首领条上有阶段刻度").toHaveCount(2);

  let yiDone = false;
  let sawShift = false;
  let maxPhase = 0;
  let phaseCount = 0;
  const end = Date.now() + FIGHT_MS;
  while (Date.now() < end) {
    const b = await boss(jia.page);
    if (b === undefined || !b.alive) break;
    const phase = await phaseOf(jia.page);
    if (phase !== null) {
      maxPhase = Math.max(maxPhase, phase.index);
      phaseCount = phase.count;
    }
    if ((await jia.page.getByTestId("hud-boss").getAttribute("data-shift").catch(() => null)) === "true") sawShift = true;
    if (!yiDone && b.hp * FULL_BPS < b.hpMax * YI_JOIN_BELOW_BPS) {
      await yiHitsOnce();
      yiDone = true;
    }
    if ((await jia.page.getByTestId("hud-target").count()) === 0) {
      await pickMonster(jia.page, bossId).catch(() => undefined);
      await jia.page.keyboard.press("Space");
    }
    await jia.page.waitForTimeout(POLL_MS);
  }
  expect((await boss(jia.page))?.alive ?? false, "狐王被打死").toBe(false);
  expect(yiDone, "乙出过手").toBe(true);
  expect(phaseCount, "首领条显示阶段数").toBeGreaterThan(1);
  expect(maxPhase, "打到最后一个阶段").toBe(phaseCount);
  expect(sawShift, "阶段切换时首领条有提示（边框提亮）").toBe(true);

  async function yiHitsOnce(): Promise<void> {
    const p = yi.page;
    await pickMonster(p, bossId);
    await p.keyboard.press("Space");
    const contribution = p.getByTestId("hud-boss-contribution");
    await expect(contribution, "乙出手后有贡献提示").toBeVisible({ timeout: UI_MS });
    await p.keyboard.press("Escape");
    const threshold = pct(bossContributionMinBps());
    await expect(contribution, "乙未达标").toHaveAttribute("data-eligible", "false", { timeout: UI_MS });
    await expect(contribution, "门槛取自配置").toContainText(`门槛 ${threshold}%`);
    await expect(contribution, "写明还差多少").toContainText("还差");
    const mine = jia.page.getByTestId("hud-boss-contribution");
    await expect(mine, "甲达标").toHaveAttribute("data-eligible", "true", { timeout: UI_MS });
    await walkTo(p, YI_RETREAT, { arriveM: 3, timeoutMs: 60_000 }).catch(() => undefined);
  }
});
