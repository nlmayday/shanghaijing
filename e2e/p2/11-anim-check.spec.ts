// 怪物出招动作验收（总指挥 2026-12-31，换图集时复用）：GM 在远离自然妖王与安全区的空地刷一只怪，验收甲开无敌站在它面前挨招。
// 用开发探针记下每次 CastStarted 的技能与 anim（casts()），以及精灵那一刻实际播的动作（castActions()，图集缺动作时是回退结果），
// 每次出招在前摇里截一张图。期望：写了 anim 的技能播 anim 指定的动作；没写的（普攻）播基础攻击动作，不播专用动作也不停在站立。
// 首领技能分阶段（boss_phase.N 只在第 N 阶段放，阶段线 MONSTER-MONSTER-TEMPLATES-V1 boss_phase.enter_hp_bps）：甲把它压到下一阶段再停手看招。
// GM 命令只对验收甲和刷出来的这只怪；收尾 DespawnEntity 删掉它、关掉无敌。怪与动作名读配置；SHJ_ANIM_MONSTER 可换别的怪（默认 m208）。
import { mkdirSync } from "node:fs";
import { expect, test, type Page } from "@playwright/test";
import { webBaseURL } from "../tests/targets";
import { entities, pickMonster, position, type Pos } from "../p1/world";
import { despawn, GM_KEY_MISSING, hasGmKey, inspectByName, instanceOf, setInvincible, spawnMonster, teleport, weakenSpawned } from "./gm";
import { monsterSkillAnims } from "./realm-config";
import { enterAsTester, JIA } from "./testers";

test.describe.configure({ mode: "serial" });
test.use({ baseURL: webBaseURL(), viewport: { width: 1920, height: 1080 } });

const MAP = "w02";
const MONSTER = process.env["SHJ_ANIM_MONSTER"] ?? "m208";
const RESOURCE = `MON_${MONSTER.toUpperCase()}_DEFAULT_SPRITE_V001`;
const OUT = new URL(`../../reports/anim-check/${MONSTER}/`, import.meta.url).pathname;
/**
 * 甲站的候选点与怪刷的位置（怪在甲北边 6 米，进仇恨半径 12 米）：黑水泽营地西边的干地。离安全区 safe_bs（110,194 半径 18）28 米以上，
 * 离自然妖王场地（184,44 一带）150 米以上，离三个刷怪带 50 米以上，离稀有巡线 25 米以上（w02 map.yaml）。GM 拒绝的点换下一个。
 */
const SPOTS: readonly { readonly stand: Pos; readonly mob: Pos }[] = [
  { stand: { x: 82, y: 190 }, mob: { x: 82, y: 184 } },
  { stand: { x: 76, y: 186 }, mob: { x: 76, y: 180 } },
  { stand: { x: 70, y: 182 }, mob: { x: 70, y: 176 } },
];
/** 压低生命上限、防御清零，甲几下就能把它推进下一阶段（阶段按生命比例算）。 */
const WEAKEN = { HP_MAX: 6_000, DEF: 0 } as const;
/** 阶段线（万分比），与 boss_phase.enter_hp_bps 一致；停手点在线下再留一点余量。 */
const PHASE_STOPS_BPS = [6_500, 3_000] as const;
const FULL_BPS = 10_000;
const WAIT_SKILL_MS = 150_000;
const PUSH_MS = 120_000;
const POLL_MS = 100;

interface SeenCast { readonly skillId: string; readonly anim: string; readonly at: number; readonly shot: string }
interface ProbeCast { readonly casterId: string; readonly skillId: string; readonly anim: string; readonly commitAtUnixMs: number }
interface CastAction { readonly resourceId: string; readonly wanted: string; readonly shown: string; readonly atMs: number }

const anims = monsterSkillAnims(MONSTER);
let page: Page;
let characterId = "";
let mobId = "";
let spawned = false;
const seen: SeenCast[] = [];
const seenKeys = new Set<string>();
/** 探针的动作记录只留最近 40 条，边看边攒。 */
const played = new Map<string, CastAction>();

const mob = async () => (await entities(page)).find((e) => e.id === mobId);
const casts = (): Promise<readonly ProbeCast[]> => page.evaluate(() => (window as unknown as { __shjDebug: { casts(): readonly ProbeCast[] } }).__shjDebug.casts());
const castActions = (): Promise<readonly CastAction[]> => page.evaluate(() => (window as unknown as { __shjDebug: { castActions(): readonly CastAction[] } }).__shjDebug.castActions());

/** 新出现的施法记下来并在前摇里截一张图；顺手攒下精灵实际播的动作。 */
async function watchOnce(): Promise<void> {
  for (const a of await castActions()) if (a.resourceId === RESOURCE) played.set(`${a.atMs}|${a.wanted}|${a.shown}`, a);
  for (const c of await casts()) {
    const key = `${c.skillId}@${c.commitAtUnixMs}`;
    if (c.casterId !== mobId || seenKeys.has(key)) continue;
    seenKeys.add(key);
    const shot = `${OUT}${String(seen.length + 1).padStart(2, "0")}-${c.skillId}.png`;
    await page.screenshot({ path: shot });
    seen.push({ skillId: c.skillId, anim: c.anim, at: Date.now(), shot });
    process.stdout.write(`[出招] ${c.skillId} anim=${c.anim === "" ? "（空，默认 attack）" : c.anim} 截图 ${shot}\n`);
  }
}

async function watchUntil(done: () => boolean, ms: number): Promise<void> {
  const end = Date.now() + ms;
  while (Date.now() < end && !done()) {
    await watchOnce();
    await page.waitForTimeout(POLL_MS);
  }
}

/** 甲普攻把它压到 stopBps 以下就按 Esc 停手（Esc 后挨打不会再自动选中它，7f778315）。 */
async function pushBelow(stopBps: number): Promise<void> {
  const end = Date.now() + PUSH_MS;
  await pickMonster(page, mobId);
  await page.keyboard.press("Space");
  while (Date.now() < end) {
    const m = await mob();
    if (m === undefined || !m.alive) throw new Error("怪在压阶段时被打死了");
    if (m.hp * FULL_BPS < m.hpMax * stopBps) break;
    await watchOnce();
    if ((await page.getByTestId("hud-target").count()) === 0) {
      await pickMonster(page, mobId).catch(() => undefined);
      await page.keyboard.press("Space");
    }
    await page.waitForTimeout(POLL_MS);
  }
  await page.keyboard.press("Escape");
  const m = await mob();
  process.stdout.write(`[压阶段] 停手时生命 ${m?.hp}/${m?.hpMax}\n`);
}

const sawSkill = (id: string) => (): boolean => seen.some((s) => s.skillId === id);

test.beforeAll(async ({ browser }) => {
  test.skip(!hasGmKey(), GM_KEY_MISSING);
  mkdirSync(OUT, { recursive: true });
  page = await (await browser.newContext({ baseURL: webBaseURL(), viewport: { width: 1920, height: 1080 } })).newPage();
  await enterAsTester(page, JIA);
});

test.afterAll(async ({ request }) => {
  if (!hasGmKey()) return;
  const log = (line: string): void => { process.stdout.write(`[收尾] ${line}\n`); };
  if (spawned) log(`DespawnEntity ${mobId} → HTTP ${(await despawn(request, instanceOf(MAP), mobId)).status}`);
  if (characterId !== "") log(`关闭验收甲无敌 → ${await setInvincible(request, characterId, false).then(() => "成功", () => "失败")}`);
  await page?.context().close();
});

test(`${MONSTER} 出招播配置里的动作（anim），普攻播基础攻击`, async ({ request }) => {
  test.setTimeout(900_000);
  characterId = (await inspectByName(request, JIA.name)).characterId;
  await setInvincible(request, characterId, true);
  for (const spot of SPOTS) {
    const placed = await teleport(request, characterId, instanceOf(MAP), spot.stand).then(() => true, () => false);
    if (!placed) continue;
    await expect.poll(async () => position(page).then((p) => Math.hypot(p.x - spot.stand.x, p.y - spot.stand.y)), { timeout: 15_000 }).toBeLessThan(2);
    await page.waitForTimeout(2_000);
    const others = (await entities(page)).filter((e) => e.kind === "monster" && e.alive && Math.hypot(e.x - spot.stand.x, e.y - spot.stand.y) < 30);
    expect(others.map((e) => `${e.templateId}#${e.id}`), "空地 30 米内没有自然怪").toEqual([]);
    const ids = await spawnMonster(request, instanceOf(MAP), MONSTER, spot.mob).catch(() => []);
    if (ids[0] === undefined) continue;
    mobId = ids[0];
    spawned = true;
    process.stdout.write(`[刷怪] ${MONSTER}#${mobId} @${spot.mob.x},${spot.mob.y}，验收甲 @${spot.stand.x},${spot.stand.y}\n`);
    break;
  }
  expect(spawned, "候选点里有一个能刷怪").toBe(true);
  await expect.poll(async () => (await mob())?.alive ?? false, { timeout: 15_000, message: "甲视野里有刷出的怪" }).toBe(true);
  await weakenSpawned(request, instanceOf(MAP), mobId, WEAKEN);
  // 先选中再 Esc：之后挨打不自动选中、不自动反击，甲只在压阶段时出手。
  await pickMonster(page, mobId);
  await page.keyboard.press("Escape");
  await page.mouse.move(5, 540);
  await expect(page.getByTestId("world-debug")).toBeHidden();

  const phased = [...anims.keys()].filter((id) => anims.get(id) !== "");
  const basic = [...anims.keys()].filter((id) => anims.get(id) === "");
  for (const [i, id] of phased.entries()) {
    if (i > 0) await pushBelow(PHASE_STOPS_BPS[i - 1] ?? 0);
    await watchUntil(() => sawSkill(id)() && basic.every((b) => sawSkill(b)()), WAIT_SKILL_MS);
    expect(sawSkill(id)(), `看到 ${id} 出招`).toBe(true);
  }

  await watchOnce();
  const actions = [...played.values()].sort((a, b) => a.atMs - b.atMs);
  process.stdout.write(`[实际播放] ${actions.map((a) => `${a.wanted}→${a.shown}`).join("，")}\n`);
  for (const id of phased) {
    const want = anims.get(id) ?? "";
    expect(seen.find((s) => s.skillId === id)?.anim, `${id} 的 CastStarted.anim 是 ${want}`).toBe(want);
    expect(actions.some((a) => a.wanted === want && a.shown === want), `精灵播了 ${want}（不是回退）`).toBe(true);
  }
  for (const id of basic) expect(seen.find((s) => s.skillId === id)?.anim, `${id} 没有专用动作`).toBe("");
  const plain = actions.filter((a) => !a.wanted.startsWith("attack_"));
  expect(plain.length, "看到普攻的出招动作").toBeGreaterThan(0);
  for (const a of plain) expect(a.shown.startsWith("attack_") || a.shown === "stance", `普攻播基础攻击（实际 ${a.shown}）`).toBe(false);
});
