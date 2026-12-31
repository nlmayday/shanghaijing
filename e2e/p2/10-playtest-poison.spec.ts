// P2-C16 试玩清单第 17 步后半：被玄蛇统领（m205，黑水泽精英点 EL-BS-2）的毒域罩住时持续掉血，走出范围后停止。
// 用测试号验收乙（第 13、18 步占着验收甲）；GM 只设乙的节点（m205 node 5–8 取 8）并把乙传送到精英点，不对自然刷新的精英下 GM 命令。
// 毒域是地面圆（skills.yaml e02_m205：GROUND_POINT、CIRCLE、PER_TICK、PERSISTENT），按开发探针 casts() 读落点与半径，
// 按 hitsTaken() 的技能 ID 把毒域伤害和远程普攻分开。不开无敌：要看真的掉血。
import { expect, test, type Page } from "@playwright/test";
import { webBaseURL } from "../tests/targets";
import { dist, hitsTaken as hitsText, holdKeys, keysToward, monsterById, position, selfBars, targetHp, walkTo, type HitTaken, type Pos } from "../p1/world";
import { circle } from "../p1/map-data";
import { GM_KEY_MISSING, hasGmKey, inspectByName, instanceOf, setNode, teleport } from "./gm";
import { aliveTemplate, casts, type CastShape } from "./elite";
import { effectDurationMs, worldTickHz } from "./realm-config";
import { closeWindows, readyForStep } from "./realm-ui";
import { enterAsTester, YI } from "./testers";

test.describe.configure({ mode: "serial" });

const MAP = "w02";
const ELITE = "m205";
const POISON_SKILL = "e02_m205";
const ELITE_POINT = circle(MAP, "spawn_circles", "sc_el_bs_2_a");
/** 开打前回血的地方：泽畔寨复活点（离精英点很远）。脱战后自然回血（out_of_combat_ms.pve 5 秒、base_regen_bps）。 */
const CAMP = circle(MAP, "respawn_points", "respawn_bs");
/** 生命回到这个比例再去精英点（后端 2026-12-31：两轮之间不回满，开跑时只剩 260/2422）。 */
const HEAL_TO = 0.9;
const HEAL_MS = 180_000;
/** 检测到毒域后走到离圆心这么近再数跳伤（米）：落点是施法时服务端认的位置，普攻会把人带走。 */
const INSIDE_M = 1;
/** m205 节点范围的上端（monster_templates node_hi 8）：不开无敌，活下来的余量大；这一步验毒域跳伤与走出后停止，不验生死（后端 2026-12-31）。 */
const NODE = 8;
const ELITE_WAIT_MS = 540_000;
const FIGHT_MS = 300_000;
/** 毒域里至少看到这么多次跳伤才算“持续掉血”。 */
const MIN_TICKS = 2;
const INSIDE_WATCH_MS = 6_000;
/** 走出毒域后离圆边多远（米），再看这么久没有新的毒域跳伤。 */
const OUT_MARGIN_M = 4;
const OUT_WATCH_MS = 4_000;
/** walkTo 没走出去（被精英卡住、被减速）时按住方向键多久。 */
const OUT_HOLD_MS = 1_500;
/** 验完退到这么远，让精英回巢（m205 回巢 30 米）。 */
const DISENGAGE_M = 40;
const POLL_MS = 150;
/** 毒域的持续伤害效果（skills.yaml e02_m205 → effects.yaml e02_field）。 */
const FIELD_EFFECT = "e02_field";
/** m205 远程普攻 n02_bolt_m205 的射程（米），走出毒域时退到它外面。 */
const BOLT_RANGE_M = 6;
/** 离精英超过这么远（米）就走近，进它的仇恨范围；不选中它（m205 远程普攻射程 6 米）。 */
const AGGRO_NEAR_M = 5;
/** 看到前摇后最多等落地这么久（e02_m205 前摇 600 毫秒）。 */
const LAND_WAIT_MS = 3_000;

let page: Page;
let characterId = "";

const allHits = async (p: Page): Promise<readonly HitTaken[]> => p.evaluate(() => window.__shjDebug?.hitsTaken?.() ?? []);
/** 毒域的伤害：按技能 ID 认（落地那一下 damageType 是 PERSISTENT，之后的跳伤 damageType 暂时为空，后端 2026-12-31 实测）。 */
const poisonHits = async (p: Page): Promise<readonly HitTaken[]> => (await allHits(p)).filter((h) => h.skillId === POISON_SKILL);
/** 探针只留最近 20 条受伤记录：按服务端 tick 数，不按条数差（满了以后条数不再变，2026-12-31 实跑数出 0 次）。 */
const lastTick = async (p: Page): Promise<number> => Math.max(0, ...(await allHits(p)).map((h) => h.tick));
const poisonSince = async (p: Page, tick: number): Promise<readonly HitTaken[]> => (await poisonHits(p)).filter((h) => h.tick > tick);

test.beforeAll(async ({ browser, request }) => {
  test.skip(!hasGmKey(), GM_KEY_MISSING);
  test.setTimeout(240_000 + HEAL_MS);
  characterId = (await inspectByName(request, YI.name)).characterId;
  await setNode(request, characterId, NODE);
  const ctx = await browser.newContext({ baseURL: webBaseURL(), viewport: { width: 1920, height: 1080 } });
  page = await ctx.newPage();
  await enterAsTester(page, YI);
  await teleport(request, characterId, instanceOf(MAP), CAMP);
  await expect
    .poll(async () => { const b = await selfBars(page); return b.hpMax > 0 ? b.hp / b.hpMax : 0; }, { timeout: HEAL_MS, intervals: [5_000], message: "在泽畔寨回血" })
    .toBeGreaterThanOrEqual(HEAL_TO);
  await teleport(request, characterId, instanceOf(MAP), ELITE_POINT);
});

test.afterAll(async () => {
  await page?.context().close();
});

test("17 后半 玄蛇统领的毒域：罩住时持续掉血，走出范围后停止", async () => {
  test.setTimeout(ELITE_WAIT_MS + FIGHT_MS + 120_000);
  await readyForStep(page);
  await expect.poll(async () => dist(await position(page), ELITE_POINT), { timeout: 30_000, message: "传送到黑水泽精英点" }).toBeLessThan(8);
  await expect.poll(async () => (await aliveTemplate(page, ELITE)) !== undefined, { timeout: ELITE_WAIT_MS, intervals: [5_000], message: "精英点等到玄蛇统领" }).toBe(true);
  const elite = await aliveTemplate(page, ELITE);
  if (elite === undefined) return;

  let field: CastShape | null = null;
  let since = 0;
  const end = Date.now() + FIGHT_MS;
  while (field === null && Date.now() < end) {
    const cast = (await casts(page)).find((c) => c.casterId === elite.id && c.skillId === POISON_SKILL && c.shape !== null);
    if (cast?.shape) {
      // 一看到前摇就记下 tick：落地那一下和之后每秒的跳伤都在这之后（e02_field 只持续 5 秒，后端 2026-12-31 按 tick 对过）。
      since = await lastTick(page);
      field = cast.shape;
      break;
    }
    // 不选中、不普攻：选中加普攻会一直自动追向精英，Esc 也取消不了，人会走出毒域（后端 2026-12-31 逐 tick 对过）。
    // 只走到精英身边进它的仇恨范围，站着让它主动打、主动放毒域。
    const now = (await monsterById(page, elite.id)) ?? elite;
    if (dist(await position(page), now) > AGGRO_NEAR_M) await walkTo(page, now, { arriveM: AGGRO_NEAR_M - 1, timeoutMs: 6_000 }).catch(() => undefined);
    await page.waitForTimeout(POLL_MS);
  }
  if (field === null) throw new Error(`打了 ${FIGHT_MS / 1000} 秒没见到玄蛇统领放毒域；受伤记录：${await hitsText(page)}`);
  // 圆心取落地那一下（技能 e02_m205 的第一条伤害）时自己的位置，比施法开始时的落点可靠（后端建议）；等不到落地就用落点。
  const landEnd = Date.now() + LAND_WAIT_MS;
  let landing = (await poisonSince(page, since))[0];
  while (landing === undefined && Date.now() < landEnd) {
    await page.waitForTimeout(POLL_MS);
    landing = (await poisonSince(page, since))[0];
  }
  const center: Pos = landing === undefined ? { x: field.x, y: field.y } : { x: landing.selfX, y: landing.selfY };

  // 站在毒域里不动；万一偏出圈才走回圆心。
  if (dist(await position(page), center) > field.radiusM - 0.5) await walkTo(page, center, { arriveM: INSIDE_M * 0.6, timeoutMs: 3_000 }).catch(() => undefined);
  const hpBefore = (await selfBars(page)).hp;
  // 落地一下加至少 MIN_TICKS 次跳伤；按服务端 tick 逐条打印再数，失败信息是结束那一刻的记录（expect.poll 的 message 只在开头算一次，2026-12-31 对不上的原因）。
  const insideEnd = Date.now() + INSIDE_WATCH_MS + 4_000;
  let seen = await poisonSince(page, since);
  while (seen.length < 1 + MIN_TICKS && Date.now() < insideEnd) {
    await page.waitForTimeout(POLL_MS);
    seen = await poisonSince(page, since);
  }
  const rows = seen.map((h) => `tick ${h.tick} ${h.damageType || "（类型空）"} ${h.hpDamage} 本人 @${h.selfX.toFixed(1)},${h.selfY.toFixed(1)}`).join("；");
  test.info().annotations.push({ type: "poison", description: `毒域圆心 @${center.x.toFixed(1)},${center.y.toFixed(1)} 半径 ${field.radiusM}；从 tick ${since} 起：${rows || "无"}` });
  expect(seen.length, `站在毒域里（离圆心 ${dist(await position(page), center).toFixed(1)} 米，半径 ${field.radiusM} 米）：落地一下加至少 ${MIN_TICKS} 次跳伤。毒域记录：${rows || "无"}；全部受伤记录：${await hitsText(page)}`).toBeGreaterThanOrEqual(1 + MIN_TICKS);
  expect((await selfBars(page)).hp, "生命在掉").toBeLessThan(hpBefore);

  // 背离精英走出圆边、退到它的远程普攻射程外（往圆心外随便一个方向走，2026-12-31 正好朝着精英，走进了下一片的落点）。
  const foe = (await monsterById(page, elite.id)) ?? elite;
  const away = Math.atan2(center.y - foe.y, center.x - foe.x) || 0;
  const outM = Math.max(field.radiusM + OUT_MARGIN_M, BOLT_RANGE_M + 1 - dist(center, foe));
  const out = { x: center.x + Math.cos(away) * outM, y: center.y + Math.sin(away) * outM };
  await walkTo(page, out, { arriveM: 1, timeoutMs: 20_000 }).catch(() => undefined);
  if (dist(await position(page), center) < field.radiusM + 1) await holdKeys(page, keysToward(await position(page), out, 0.2), OUT_HOLD_MS);
  expect(dist(await position(page), center), "已经走出毒域（离圆边至少 1 米）").toBeGreaterThan(field.radiusM + 1);
  // 只认这一片的跳伤：它从落地起只存续 e02_field 的持续时长，之后的毒域伤害都是后来新放的（后端建议按 tick 窗口认）。
  const landTick = landing?.tick ?? since;
  const windowEnd = landTick + Math.ceil((effectDurationMs(FIELD_EFFECT) / 1000) * worldTickHz());
  const outAt = await lastTick(page);
  await page.waitForTimeout(OUT_WATCH_MS);
  const after = (await poisonSince(page, outAt)).filter((h) => h.tick <= windowEnd);
  const afterRows = (await poisonSince(page, since)).map((h) => `tick ${h.tick} ${h.hpDamage} 本人 @${h.selfX.toFixed(1)},${h.selfY.toFixed(1)}${h.tick > windowEnd ? "（窗口外）" : ""}`).join("；");
  expect(after, `走出范围后这一片不再掉血（落地 tick ${landTick}，窗口到 ${windowEnd}，走出时 tick ${outAt}）：${afterRows}`).toEqual([]);

  // 脱离：退远让精英回巢，不留在精英身边。
  // 有目标才按 Esc（没有目标时 Esc 打开系统菜单）。
  if ((await targetHp(page)) !== null) await page.keyboard.press("Escape");
  const back = { x: center.x + Math.cos(away) * DISENGAGE_M, y: center.y + Math.sin(away) * DISENGAGE_M };
  await walkTo(page, back, { arriveM: 3, timeoutMs: 60_000 }).catch(() => undefined);
  await closeWindows(page);
});
