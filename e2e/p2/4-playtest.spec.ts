// P2-C16 试玩清单（docs/tasks/P2/README.md“试玩清单”）的端到端脚本，单人部分按清单顺序走同一个新号。
// 本轮（总指挥 2026-12-29）实现不靠 GM 加速的步骤：1–3 注册建青冥剑宗角色走强制教学、4 MQ102、5 青丘打怪与掉落、7 装备详情。
// 靠 GM 的步骤（9、12、13、14、18）写好骨架、跳过，标“等 GM 钥匙授权”；别的文件已覆盖的步骤在这里注明出处。
// 资产结果读服务端下发的视图（开发构建探针 window.__shjAsset），不只看界面。
import { expect, test, type APIRequestContext, type Browser, type Page } from "@playwright/test";
import { call, apiToken, freshAccount, randomHanName } from "../tests/accounts";
import { LOCAL_DIST_LAUNCH_ARGS, localDistDir } from "../tests/local-dist";
import { webBaseURL } from "../tests/targets";
import { playTutorial } from "../tests/tutorial-run";
import { ensureAlive, enterWorld } from "../tests/world-entry";
import { fightUntil } from "../p1/combat";
import { deaths, dist, entities, position, walkTo, type Pos } from "../p1/world";

test.use({ baseURL: webBaseURL(), viewport: { width: 1920, height: 1080 }, ...(localDistDir() === null ? {} : { launchOptions: { args: [...LOCAL_DIST_LAUNCH_ARGS] } }) });
test.describe.configure({ mode: "serial" });

const ROLE = "p2-playtest";
/** 清单第 1 步按总指挥 2026-12-29 裁定用青冥剑宗：本阶段只有它可建（classes.yaml creatable_this_phase）。丹修等 F03 开放后改回。 */
const CLASS_ID = "qmj";
const GM_PENDING = "等 GM 钥匙授权";
/** 02_requirements/14§16 第 8 条：强制教学中位时长不超过 3 分钟（单次实跑只记录，超出记为注释，不判失败）。 */
const TUTORIAL_TARGET_MS = 180_000;
/** data/maps/w01/map.yaml npc_qh_01_stand（陆沉舟：MQ101 接交、MQ102 接取）。 */
const GUIDE_STAND: Pos = { x: 25, y: 30 };
/** npc_wl_02_stand（鹿青崖：MQ102 交付人，quests.yaml submit_npc_id）。 */
const LU_STAND: Pos = { x: 35, y: 42.5 };
const ROW_WAIT_MS = 15_000;
const STAND_MATCH_M = 2;
/** 草谷（p1/w01.ts GRASS 一带，m101、m102 刷新点）。 */
const GRASS: Pos = { x: 72, y: 52 };
const KILLS = 3;
/** 钱包币种 ID（currencies.yaml spirit_stone；探针里大小写按服务端原样，比较时不分大小写）。 */
const SPIRIT_STONE = "spirit_stone";
/** reward_bundles.yaml bundle_mq102：两份绑定的一阶回血药。 */
const MQ102_POTION = "item_hp_potion_t1";
const MQ102_POTIONS = 2;
/** 三处调查目标在追踪栏里的文案（loc.quest.obj.obj_mq102_trace_1..3）：按它判进度，不看整条追踪文字（寻路状态也在里面）。 */
const CLUE_LABELS = ["调查第一处狐火痕迹", "调查第二处狐火痕迹", "调查第三处狐火痕迹"] as const;
/** 点 NPC 前站到离站位这么远的南侧：站在 NPC 身上时点击会落在自己身上，菜单打不开（2026-12-29 实跑）。 */
const NPC_STANDOFF_M = 3;
const NAV_TIMEOUT_MS = 300_000;
/** 寻路中位置这么久没变算卡住。 */
const STALL_MS = 15_000;
/** 按 F 调查最多试几次、每次等多久（读条被打断时重按）。 */
const INTERACT_ATTEMPTS = 3;
const INTERACT_WAIT_MS = 12_000;
/** 按 F 后多久读屏幕中间的提示。 */
const NOTICE_READ_MS = 800;
/** 追踪栏里任务目标全部完成时的标记（loc 可提交）。 */
const COMPLETABLE_TAG = "可提交";

interface Holding { readonly templateId: string; readonly amount: number }
interface Snapshot {
  readonly wallets: readonly { readonly currencyId: string; readonly balance: string }[];
  readonly holdings?: readonly Holding[];
}

let page: Page;

const snapshot = (): Promise<Snapshot> => page.evaluate(() => (window as unknown as { __shjAsset: { snapshot(): Snapshot } }).__shjAsset.snapshot());
const stones = async (): Promise<number> => Number((await snapshot()).wallets.find((w) => w.currencyId.toLowerCase() === SPIRIT_STONE)?.balance ?? 0);
const held = async (templateId: string): Promise<number> => ((await snapshot()).holdings ?? []).filter((h) => h.templateId === templateId).reduce((n, h) => n + h.amount, 0);
const expText = (): Promise<string> => page.getByTestId("hud-exp-value").innerText();

/** 点世界里的一个点；liftPx 往上抬（点单位时点身体，和玩家一样，不点正脚底）。 */
async function clickWorld(at: Pos, liftPx = 0): Promise<void> {
  const p = await page.evaluate(({ x, y }) => window.__shjDebug?.screenAt?.(x, y) ?? null, at);
  if (p === null) throw new Error("调试对象没有 screenAt：部署带它的版本，或设 SHJ_LOCAL_DIST 用本机构建");
  await page.mouse.click(p.x, p.y - liftPx);
}

/** 点 NPC 时点在脚底上方这么多像素（身体中部）。 */
const NPC_BODY_LIFT_PX = 30;

/** 走到站位旁点那里的 NPC，等服务菜单。 */
async function openNpc(stand: Pos): Promise<void> {
  if (await page.getByTestId("npc-menu").isVisible().catch(() => false)) await page.keyboard.press("Escape");
  await walkTo(page, { x: stand.x, y: stand.y - NPC_STANDOFF_M }, { arriveM: 1, timeoutMs: 120_000 });
  const npc = (await entities(page)).find((e) => e.kind !== "monster" && e.kind !== "player" && dist(e, stand) <= STAND_MATCH_M);
  if (npc === undefined) throw new Error(`站位 ${JSON.stringify(stand)} 旁没有 NPC，停在 ${JSON.stringify(await position(page))}`);
  await clickWorld(npc, NPC_BODY_LIFT_PX);
  await expect(page.getByTestId("npc-menu")).toBeVisible({ timeout: 15_000 });
}

/** 在站位的 NPC 菜单里点带 tag（可接、对话、可交付）的任务行，翻完对白后确认或选第一个选项。
 *  任务状态变化随推送到，行一时没出现就关了菜单重开再找。 */
async function questRow(stand: Pos, tag: string): Promise<void> {
  const deadline = Date.now() + ROW_WAIT_MS;
  for (;;) {
    if (!(await page.getByTestId("npc-menu").isVisible().catch(() => false))) await openNpc(stand);
    const row = page.getByTestId("npc-menu").getByRole("menuitem").filter({ hasText: tag }).first();
    if (await row.isVisible().catch(() => false)) {
      await row.click();
      break;
    }
    if (Date.now() > deadline) throw new Error(`NPC 菜单里没有“${tag}”行：${(await page.getByTestId("npc-menu").innerText()).replace(/\s+/gu, " ")}`);
    await page.keyboard.press("Escape");
    await page.waitForTimeout(1_500);
  }
  const talk = page.getByTestId("npc-quest-talk");
  await expect(talk).toBeVisible();
  for (let i = 0; i < 8; i += 1) {
    const next = talk.getByRole("button", { name: "继续" });
    if (!(await next.isVisible().catch(() => false))) break;
    await next.click();
  }
  const option = talk.locator(".npc-talk__options button").first();
  if (await option.isVisible().catch(() => false)) await option.click();
  else await talk.getByRole("button", { name: /接受任务|交付任务/u }).click();
  await expect(talk).toBeHidden({ timeout: 10_000 });
}

/** 卡住时的现场：移动锁、移速、生命状态、施法、最近四条移动上报。 */
async function stallProbe(): Promise<string> {
  return page.evaluate(() => {
    const d = (window as unknown as { __shjDebug?: { self: () => Record<string, unknown> | null; sends?: () => readonly unknown[] } }).__shjDebug;
    const s = d?.self() ?? null;
    const out = { locks: s?.moveLocks, speed: s?.effectiveMoveSpeedMmS, life: s?.lifeState, casting: s?.casting, sends: (d?.sends?.() ?? []).slice(-4) };
    return JSON.stringify(out, (_k, v: unknown) => (typeof v === "bigint" ? String(v) : v));
  });
}

/** 点追踪条目寻路到第 n 处调查点，出现交互按钮后按 F；追踪栏里这一处的文案消失才算调查成功。 */
async function investigate(label: string, n: number): Promise<void> {
  if (await page.getByTestId("npc-menu").isVisible().catch(() => false)) await page.keyboard.press("Escape");
  const entry = page.getByTestId("hud-quest-entry").first();
  await expect(entry, `追踪栏应显示“${label}”`).toContainText(label, { timeout: 15_000 });
  await entry.click();
  // 调查点之间最远百余米：寻路停了（data-nav none、stopped）就再点一次追踪条目。
  const deadline = Date.now() + NAV_TIMEOUT_MS;
  let last = await position(page);
  let stillSince = Date.now();
  while (!(await page.getByTestId("world-interact").isVisible().catch(() => false))) {
    if (Date.now() > deadline) throw new Error(`第 ${n} 处狐火痕迹没走到，停在 ${JSON.stringify(await position(page))}`);
    const nav = await entry.getAttribute("data-nav").catch(() => null);
    const at = await position(page);
    if (Math.hypot(at.x - last.x, at.y - last.y) > 0.05) {
      last = at;
      stillSince = Date.now();
    } else if (nav === "navigating" && Date.now() - stillSince > STALL_MS) {
      // 2026-12-29 实跑：寻路中途原地不动、追踪栏仍是“寻路中”、无服务端纠正；记下现场再点一次，问题单独上报。
      test.info().annotations.push({ type: "nav-stall", description: `第 ${n} 处 ${JSON.stringify(at)} ${await stallProbe()}` });
      await entry.click();
      stillSince = Date.now();
    }
    if (nav === "none" || nav === "stopped") await entry.click();
    await page.waitForTimeout(1_000);
  }
  // 最后一处完成后追踪栏保留这行目标、改标“可提交”。
  const done = async (): Promise<boolean> => { const t = await entry.innerText(); return !t.includes(label) || t.includes(COMPLETABLE_TAG); };
  // 2026-12-29 实跑：第三处按 F 后交互按钮还在、目标仍 0/1（读条疑被路过的怪打断）；按钮还在就再按，最多三次，每次都记下现场。
  for (let attempt = 1; attempt <= INTERACT_ATTEMPTS; attempt += 1) {
    await page.keyboard.press("KeyF");
    // 被拒时服务端回执带错误码，屏幕中间按文案提示（会淡出，按完马上读）。
    await page.waitForTimeout(NOTICE_READ_MS);
    const notice = (await page.locator(".world__notice").allInnerTexts().catch(() => [])).join(" / ");
    const ok = await expect.poll(done, { timeout: INTERACT_WAIT_MS }).toBe(true).then(() => true, () => false);
    if (ok) return;
    // 按钮 aria-disabled 为 true 表示上一个请求还在等回执（F 会被忽略）。
    const busy = await page.getByTestId("world-interact").getAttribute("aria-disabled").catch(() => null);
    test.info().annotations.push({ type: "interact-retry", description: `第 ${n} 处第 ${attempt} 次 提示「${notice}」 等回执=${busy ?? "否"} ${await stallProbe()}` });
    if (!(await page.getByTestId("world-interact").isVisible().catch(() => false))) break;
  }
  expect(await done(), `按 F 后“${label}”应完成`).toBe(true);
}

async function createCharacter(request: APIRequestContext): Promise<void> {
  await freshAccount(request, ROLE);
  const token = await apiToken(request, ROLE);
  const r = await call(request, "CreateCharacter", { requestId: `e2e-${ROLE}-${Date.now()}`, name: randomHanName(), classId: CLASS_ID, appearance: { presetId: "default" } }, token);
  expect(r.status, `建角失败：${JSON.stringify(r.json)}`).toBe(200);
}

test.beforeAll(async ({ browser }: { browser: Browser }) => {
  page = await browser.newPage();
});
test.afterAll(async () => {
  await page.close();
});

test("1–3 注册、建角、强制教学（拾取门派武器、穿戴、技能击败），接交 MQ101", async ({ request }) => {
  test.setTimeout(900_000);
  await createCharacter(request);
  await enterWorld(page, request, ROLE, { openDebug: false });
  const step = await page.evaluate(() => window.__shjDebug?.tutorial?.()?.stepId ?? null);
  expect(step, "新角色进世界应在强制教学第一步").toBe("tut_forced_move");
  const stonesBefore = await stones();
  const started = Date.now();
  await playTutorial(page);
  const tookMs = Date.now() - started;
  test.info().annotations.push({ type: "tutorial-ms", description: String(tookMs) });
  if (tookMs > TUTORIAL_TARGET_MS) test.info().annotations.push({ type: "slow", description: `教学用时 ${tookMs} 毫秒，超过 3 分钟（脚本走位比人慢，只记录）` });
  // 教学打狐灵给灵石；穿戴后属性增量等于对比预告由 p2/3-equip-delta 覆盖。
  expect(await stones(), "教学打狐灵后灵石应增加").toBeGreaterThan(stonesBefore);
  // 教学结束时 MQ101（山海初行）可接：接取、与陆沉舟交谈（对话行选项）、交付，修为与灵石增加。
  await questRow(GUIDE_STAND, "可接");
  await questRow(GUIDE_STAND, "对话");
  const stonesMid = await stones();
  const expMid = await expText();
  await questRow(GUIDE_STAND, "可交付");
  await expect.poll(stones, { timeout: 15_000, message: "MQ101 交付后灵石应增加" }).toBeGreaterThan(stonesMid);
  await expect.poll(expText, { timeout: 10_000, message: "MQ101 交付后修为应变化" }).not.toBe(expMid);
});

test("4 MQ102：陆沉舟接取、调查三处狐火痕迹、向鹿青崖回报，获得两份绑定归血散", async () => {
  test.setTimeout(900_000);
  await questRow(GUIDE_STAND, "可接");
  if (await page.getByTestId("npc-menu").isVisible().catch(() => false)) await page.keyboard.press("Escape");
  for (const [i, label] of CLUE_LABELS.entries()) await investigate(label, i + 1);
  const potionsBefore = await held(MQ102_POTION);
  await questRow(LU_STAND, "可交付");
  await expect.poll(() => held(MQ102_POTION), { timeout: 15_000 }).toBe(potionsBefore + MQ102_POTIONS);
});

test("5 草谷刷怪：每只怪死后修为与灵石增加；地上掉落带归属保护倒计时", async () => {
  test.setTimeout(600_000);
  if (await page.getByTestId("npc-menu").isVisible().catch(() => false)) await page.keyboard.press("Escape");
  await ensureAlive(page);
  await walkTo(page, GRASS, { arriveM: 4, timeoutMs: 180_000 });
  const exp0 = await expText();
  const stones0 = await stones();
  const dead0 = (await deaths(page)).length;
  await fightUntil(page, async () => (await deaths(page)).length >= dead0 + KILLS, 300_000);
  await expect.poll(expText, { timeout: 10_000, message: "打怪后修为应变化" }).not.toBe(exp0);
  expect(await stones(), "打怪后灵石应增加").toBeGreaterThan(stones0);
  // 掉落是概率事件：有掉落时核对拾取列表写出保护剩余秒数，没有时记一条注释，不判失败。
  const loot = page.getByTestId("loot-list");
  if (await loot.isVisible().catch(() => false)) await expect(loot).toContainText(/\d+\s*秒/u);
  else test.info().annotations.push({ type: "no-drop", description: `${KILLS} 只怪没有掉落，保护倒计时这次没核对` });
});

test("7 装备详情：品阶与绑定（与身上同部位的差值见 p2/3-equip-delta）", async () => {
  test.setTimeout(120_000);
  await page.keyboard.press("KeyB");
  const grid = page.getByTestId("bag-grid");
  await expect(grid).toBeVisible();
  // 只看装备：材料与药品的提示没有品阶行（2026-12-29 实跑第一格是材料）。
  // 背包的品类切换不是 tab 角色，按窗口里的文字点。
  await page.locator(".ui-window").filter({ has: grid }).getByText("装备", { exact: true }).first().click({ timeout: 5000 });
  const items = grid.locator("[data-item-id]");
  test.skip((await items.count()) === 0, "背包里没有装备（教学武器已穿上、刷怪没掉装备）");
  await items.first().hover();
  const tip = page.locator(".ui-item-tip").first();
  await expect(tip).toBeVisible();
  await expect(tip.locator(".ui-item-tip__quality")).not.toBeEmpty();
  await expect(tip.locator(".ui-item-tip__bound, .ui-item-tip__flag").first()).toBeVisible();
  await page.keyboard.press("KeyB");
});

// 以下步骤别处已覆盖或本轮不做，列在这里保持与清单一一对应。
test.skip("6 乙点甲的掉落：保护期提示、到期同时拾取只一人得到（两台设备，下一批）", () => undefined);
test.skip("8 背包满时掉落留在地上继续倒计时（塞满背包需要 GM 发物品，" + GM_PENDING + "）", () => undefined);
test.skip("9 修为到阈值弹出炼气中期、第二技能槽解锁（GM 给修为，" + GM_PENDING + "）", () => undefined);
test.skip("10 买归血散连点只扣一次（见 p2/1-asset-once 购买一条）", () => undefined);
test.skip("11 卖出、回购、存仓（见 p2/1-asset-once 出售一条；回购与存仓下一批）", () => undefined);
test.skip("12 炼气后期切功法与战斗中不能切（GM 设节点，" + GM_PENDING + "）", () => undefined);
test.skip("13 精英青丘妖卫扇形预警与 MQ105（需要境界，GM 设节点，" + GM_PENDING + "）", () => undefined);
test.skip("14 甲乙打九尾狐王：阶段提示与贡献资格（GM 设节点，" + GM_PENDING + "）", () => undefined);
test.skip("15–17 回城读条、山海城安全区与传送未发现、黑水泽深泽减速（下一批）", () => undefined);
test.skip("18 炼气圆满突破筑基（GM 给修为，" + GM_PENDING + "）", () => undefined);
test.skip("19 断网 5 秒资产不变（见 p2/1-asset-once 最后一条）", () => undefined);
test.skip("20 一键跳过教学、删除与恢复角色、设置跨设备（下一批）", () => undefined);
