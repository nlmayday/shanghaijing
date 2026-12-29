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
import { deaths, dist, entities, position, walkLine, walkTo, type Pos } from "../p1/world";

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
  if ((await items.count()) === 0) await page.keyboard.press("KeyB");
  test.skip((await items.count()) === 0, "背包里没有装备（教学武器已穿上、刷怪没掉装备）");
  await items.first().hover();
  const tip = page.locator(".ui-item-tip").first();
  await expect(tip).toBeVisible();
  await expect(tip.locator(".ui-item-tip__quality")).not.toBeEmpty();
  await expect(tip.locator(".ui-item-tip__bound, .ui-item-tip__flag").first()).toBeVisible();
  await page.keyboard.press("KeyB");
});

// 以下步骤别处已覆盖或本轮不做，列在这里保持与清单一一对应。
test.skip("6 乙点甲的掉落：保护期提示、到期同时拾取只一人得到（两台设备，见 p2/5-playtest-two）", () => undefined);
test.skip("8 背包满时掉落留在地上继续倒计时（塞满背包需要 GM 发物品，" + GM_PENDING + "）", () => undefined);
test.skip("9 修为到阈值弹出炼气中期、第二技能槽解锁（GM 给修为，" + GM_PENDING + "）", () => undefined);
test.skip("10 买归血散连点只扣一次（见 p2/1-asset-once 购买一条）", () => undefined);
test.skip("11 卖出、回购、存仓（见 p2/1-asset-once 出售一条；回购与存仓下一批）", () => undefined);
test.skip("12 炼气后期切功法与战斗中不能切（GM 设节点，" + GM_PENDING + "）", () => undefined);
test.skip("13 精英青丘妖卫扇形预警与 MQ105（需要境界，GM 设节点，" + GM_PENDING + "）", () => undefined);
test.skip("14 甲乙打九尾狐王：阶段提示与贡献资格（GM 设节点，" + GM_PENDING + "）", () => undefined);

// —— 15–17：回城读条、山海城安全区与传送、黑水泽界碑与深泽（不靠 GM）——
/** recall_rules recall_hotkey：读条 10 秒（NPC-RECALL-V1 hotkey_channel_ms），走动打断后 30 秒冷却（interrupt_cooldown_ms）。 */
const RECALL_CHANNEL_MS = 10_000;
const RECALL_COOLDOWN_MS = 30_000;
/** 回城前站的野外点：草谷西南的驿路边，离刷怪圈和营地都有距离（w01 sp_qh_* 与 safe_qh 之间）。 */
const RECALL_FROM: Pos = { x: 55, y: 22 };
/** 青丘驿安全区（data/maps/w01/map.yaml safe_qh 圆心与半径）：回城落点在圈里。 */
const QH_CAMP: Pos = { x: 28, y: 28 };
const QH_CAMP_R = 18;
/** 各图出口与对端落点（map.yaml 的 GATE 标记与 portals.yaml 的 arrival_point）。 */
const GATE_QH_CITY: Pos = { x: 14, y: 38 };
const GATE_QH_CITY_EAST: Pos = { x: 22, y: 38 };
const GATE_SH_BS: Pos = { x: 154, y: 84 };
const GATE_BS_CITY: Pos = { x: 98, y: 204 };
/** 山海驿丞（npc_sh_11_stand，区域传送）。 */
const COURIER_STAND: Pos = { x: 83, y: 39.5 };
/** 山海城东南斜街的中线（从东南门 150,22 到驿站 82,40），由东往西。 */
/**
 * 山海城里的步行路线（按 data/maps/town01 的房子占地挑的空地；2026-12-29 实跑按键直走卡在 102,28.8，
 * 点地点进房子提示无法到达）。东南斜街的中线穿过 25 号房（94–102, 30.5–37.5），从 23、25 号房之间的空隙绕到它北面。
 */
const SE_GATE_TO_COURIER: readonly Pos[] = [{ x: 140, y: 24.6 }, { x: 128, y: 27.8 }, { x: 118, y: 31.5 }, { x: 104.5, y: 32 }, { x: 104.5, y: 40 }, { x: 90, y: 40 }];
/** 驿站到东门：经 23、25 号房之间的空隙往北，沿东大街的南侧（灯柱在 85.5–86.5）往东。 */
const COURIER_TO_E_GATE: readonly Pos[] = [{ x: 90, y: 40 }, { x: 104.5, y: 40 }, { x: 112, y: 44 }, { x: 118, y: 60 }, { x: 118, y: 83.5 }, { x: 146, y: 83.5 }];

async function walkRoute(route: readonly Pos[]): Promise<void> {
  // 按键在斜视角里是八方向折线，会蹭进阻挡的尖角（2026-12-29 实跑停在南面城台的角 108,30）；每段改点地，寻路绕开。
  for (const via of route) await clickWalk(via, 1.5, 60_000);
}
/** 走进泽畔寨界碑发现半径（landmarks.yaml lm_bs_waystone discover_radius_m 8）以内的点。 */
const BS_WAYSTONE_NEAR: Pos = { x: 108, y: 190 };
/** transport.yaml：山海城到泽畔寨的费用（黑水泽筑基档 71 灵石）。 */
const ZEPAN_COST = 71;
/** 深泽（w02 第一块 bog，85–105 × 141–161）里量速往东走的方向点。 */
const BOG_EAST: Pos = { x: 103, y: 152 };
const ZEPAN_MAP = "黑水泽";
/** 攒灵石时多留的余量。 */
const STONE_MARGIN = 5;
/** 攒灵石最多花多久、每段（到被打倒或攒够）最多多久。 */
const FARM_MS = 720_000;
const FARM_LEG_MS = 240_000;
/** 深泽 dz_bs_1 里的样点（server/internal/world/w02_marsh_test.go 用的同一点）。 */
const BOG_POINT: Pos = { x: 95, y: 152 };
const MAP_SWITCH_MS = 30_000;

/** 是否在战斗中：HUD 自身框右下的战斗标记（脱战后消失）。 */
const inCombat = async (): Promise<boolean> => (await page.getByTestId("hud-combat").count()) > 0;
/** 量移速：点地往 toward 方向走 SPEED_LEG_M 米，按实际走的距离 ÷ 用时（米/秒）。看玩家看得到的快慢，不读内部字段。 */
const SPEED_LEG_M = 6;
const SPEED_POLL_MS = 100;
async function measureSpeed(toward: Pos): Promise<number> {
  const from = await position(page);
  const d = dist(from, toward);
  const target = { x: from.x + ((toward.x - from.x) / d) * SPEED_LEG_M, y: from.y + ((toward.y - from.y) / d) * SPEED_LEG_M };
  await clickWorld(target);
  const t0 = Date.now();
  let moved = false;
  let start = t0;
  let startPos = from;
  for (;;) {
    await page.waitForTimeout(SPEED_POLL_MS);
    const at = await position(page);
    if (!moved && dist(at, from) > 0.2) {
      moved = true;
      start = Date.now();
      startPos = at;
    }
    if (dist(at, target) < 0.5 || Date.now() - t0 > 15_000) return dist(startPos, at) / Math.max(0.001, (Date.now() - start) / 1000);
  }
}
const mapName = (): Promise<string> => page.getByTestId("hud-map-name").innerText();
/** 读条条的状态；条不在（读完、冷却到点）为 null。不等元素出现，免得读完后一直卡在上一个值。 */
const recallState = async (): Promise<string | null> => {
  const bar = page.getByTestId("hud-recall");
  return (await bar.count()) === 0 ? null : bar.getAttribute("data-state", { timeout: 1_000 }).catch(() => null);
};

/** 走进出口圈，等 HUD 地图名换成 to，再站稳（落点离出口约 10 米）。 */
async function hopTo(gate: Pos, to: string, walk: typeof walkTo): Promise<void> {
  const from = await mapName();
  await walk(page, gate, { arriveM: 1, timeoutMs: MAP_SWITCH_MS * 2, onStep: async () => (await mapName()) !== from }).catch(() => undefined);
  await expect.poll(mapName, { timeout: MAP_SWITCH_MS, message: `从 ${from} 走进出口 ${JSON.stringify(gate)} 没换到 ${to}` }).toBe(to);
  await page.waitForTimeout(1_000);
}

/** 点地走一段最远多少米（目标点要在屏幕里，点地后客户端自己寻路绕开建筑）。 */
const CLICK_STEP_M = 9;
const CLICK_LEG_MS = 8_000;

/** 点地走到 to 附近：山海城的房子是有占地的摆件，按键直走会卡在墙角（2026-12-29 实跑两次停在 102,28.8）。 */
async function clickWalk(to: Pos, arriveM: number, timeoutMs: number): Promise<void> {
  const deadline = Date.now() + timeoutMs;
  for (;;) {
    const at = await position(page);
    const d = dist(at, to);
    if (d <= arriveM) return;
    if (Date.now() > deadline) throw new Error(`点地没走到 ${JSON.stringify(to)}：停在 ${JSON.stringify(at)}`);
    const k = Math.min(1, CLICK_STEP_M / d);
    await clickWorld({ x: at.x + (to.x - at.x) * k, y: at.y + (to.y - at.y) * k });
    const legEnd = Date.now() + CLICK_LEG_MS;
    let last = at;
    while (Date.now() < legEnd) {
      await page.waitForTimeout(600);
      const now = await position(page);
      if (dist(now, last) < 0.05) break;
      last = now;
    }
  }
}

/** 打开山海驿丞的区域传送窗口：点地走近，再点他（点 NPC 会自己走过去）。 */
async function openTeleport(): Promise<void> {
  // 从东南门进城走东南路线，从东门回城走东门路线的反向。
  const at = await position(page);
  await walkRoute(at.y > 60 ? [...COURIER_TO_E_GATE].reverse().slice(1) : SE_GATE_TO_COURIER);
  await clickWalk(COURIER_STAND, 8, 60_000);
  const npc = (await entities(page)).find((e) => e.kind !== "monster" && e.kind !== "player" && dist(e, COURIER_STAND) <= STAND_MATCH_M);
  if (npc === undefined) throw new Error(`驿丞站位旁没有 NPC，停在 ${JSON.stringify(await position(page))}`);
  await clickWorld(npc, NPC_BODY_LIFT_PX);
  const menu = page.getByTestId("npc-menu");
  // 只有一项服务的 NPC 点了直接开窗口，不弹菜单。
  const rows = page.getByTestId("teleport-row");
  await expect(menu.or(rows.first())).toBeVisible({ timeout: 20_000 });
  if (await menu.isVisible()) await menu.getByRole("menuitem").filter({ hasText: "区域传送" }).click();
  await expect(rows.first()).toBeVisible({ timeout: 15_000 });
}

/** 区域传送按地图列一行（落点是那张图的营地）：传送黑水泽，落点泽畔寨。 */
const zepanRow = () => page.getByTestId("teleport-row").filter({ hasText: ZEPAN_MAP });

test("15 野外按回城：出现读条，走动一步就中断并提示原因；冷却后站着读完回到青丘驿", async () => {
  test.setTimeout(900_000);
  await ensureAlive(page);
  // 第 17 步传送要 71 灵石，新号走到这里约 50：先在草谷多打几只攒够（每只 3–4 灵石）。
  // 一次实跑（2026-12-29）连打十分钟被打倒：倒下就复活（回青丘驿、满血）再回草谷接着打。
  const enough = async (): Promise<boolean> => (await stones()) >= ZEPAN_COST + STONE_MARGIN;
  const down = async (): Promise<boolean> => (await page.getByTestId("hud-self").getAttribute("data-alive")) === "false";
  const farmDeadline = Date.now() + FARM_MS;
  while (!(await enough())) {
    if (Date.now() > farmDeadline) throw new Error(`攒灵石超时：现有 ${await stones()}，要 ${ZEPAN_COST + STONE_MARGIN}`);
    await ensureAlive(page);
    await walkTo(page, GRASS, { arriveM: 4, timeoutMs: 180_000 });
    await fightUntil(page, async () => (await enough()) || (await down()), FARM_LEG_MS).catch(() => undefined);
  }
  await ensureAlive(page);
  await walkTo(page, RECALL_FROM, { arriveM: 2, timeoutMs: 90_000 });
  await expect.poll(inCombat, { timeout: 30_000, message: "回城前应脱离战斗" }).toBe(false);
  const button = page.getByRole("button", { name: /^回城/u });
  await button.click();
  await expect.poll(recallState, { timeout: 5_000 }).toBe("channeling");
  await expect(page.getByTestId("hud-recall").getByRole("progressbar", { name: "回城" })).toBeVisible();
  // 走一步：按住方向键一小会儿。
  await page.keyboard.down("KeyD");
  await page.waitForTimeout(400);
  await page.keyboard.up("KeyD");
  await expect.poll(recallState, { timeout: 5_000 }).toBe("interrupted");
  // 移动打断显示“回城已取消：移动了”（RecallBar 把玩家自己移动归为取消），受击等显示“回城被打断：…”；两种都写出原因。
  await expect(page.getByTestId("hud-recall")).toContainText(/回城(已取消|被打断)：\S+/u);
  // 冷却过了再按，站着读完。
  await page.waitForTimeout(RECALL_COOLDOWN_MS + 2_000);
  await expect.poll(inCombat, { timeout: 30_000 }).toBe(false);
  await button.click();
  await expect.poll(recallState, { timeout: 5_000 }).toBe("channeling");
  // 读完后客户端不留“已回城”状态，读条条直接消失（recall-view.ts 只在服务端有读条时给出 channeling）。
  await expect.poll(recallState, { timeout: RECALL_CHANNEL_MS + 10_000 }).toBeNull();
  expect(await mapName()).toBe("青丘外围");
  const at = await position(page);
  expect(dist(at, QH_CAMP), `回城落点 ${JSON.stringify(at)} 应在青丘驿安全区里`).toBeLessThanOrEqual(QH_CAMP_R);
});

test("16 走进山海城：技能键全部禁用并提示安全区；传送黑水泽（落点泽畔寨）显示未发现，灵石不变", async () => {
  test.setTimeout(240_000);
  await ensureAlive(page);
  // 斜着从营地中心走过去会卡在牌楼柱子上（2026-12-29 实跑停在 18,33）：先到牌楼正东，再直着往西走进出口。
  await walkTo(page, GATE_QH_CITY_EAST, { arriveM: 1.5, timeoutMs: 60_000 });
  await hopTo(GATE_QH_CITY, "山海城", walkLine);
  const keys = page.locator("[data-testid^='skill-key-'][data-slot]");
  await expect(keys.first()).toBeVisible();
  await expect.poll(async () => (await keys.evaluateAll((els) => els.map((e) => e.getAttribute("data-state")))).every((st) => st === "safe-zone"), { timeout: 10_000, message: "城里技能键都应是安全区禁用" }).toBe(true);
  await page.keyboard.press("Digit1");
  await expect(page.getByText("安全区内不能施放攻击技能").first()).toBeVisible({ timeout: 5_000 });
  const before = await stones();
  await openTeleport();
  await zepanRow().click();
  await expect(zepanRow()).toHaveAttribute("data-blocked", "true");
  // 界面文案 loc.ui.map.teleport.block.undiscovered（“未发现：先徒步到达这个营地并激活界碑。”），清单措辞已与它一致（总指挥 2026-12-29）。
  await expect(page.getByTestId("teleport-blocked-reason")).toContainText("未发现");
  await page.waitForTimeout(1_000);
  expect(await stones(), "被拒的传送不扣灵石").toBe(before);
  await page.keyboard.press("Escape");
});

test("17 步行进黑水泽激活泽畔寨界碑；回山海城传送黑水泽（落点泽畔寨）扣 71 灵石并到达；深泽里明显变慢", async () => {
  test.setTimeout(420_000);
  await ensureAlive(page);
  // 清单写经青丘东侧出口步行进黑水泽；那条路要穿过整片黑水泽的刷怪区（新号炼气初期），这里改走山海城东门，
  // 落在泽畔寨旁（bs_arr_city），同样是第一次徒步到达并激活界碑（24§6.1）。
  await walkRoute(COURIER_TO_E_GATE);
  await hopTo(GATE_SH_BS, "黑水泽", walkLine);
  await walkLine(page, BS_WAYSTONE_NEAR, { arriveM: 1.5, timeoutMs: 60_000 });
  await page.waitForTimeout(2_000);
  await hopTo(GATE_BS_CITY, "山海城", walkLine);
  const before = await stones();
  expect(before, "灵石要够一次传送").toBeGreaterThanOrEqual(ZEPAN_COST);
  await openTeleport();
  await expect(zepanRow()).toHaveAttribute("data-blocked", "false", { timeout: 10_000 });
  await zepanRow().click();
  const dialog = page.getByRole("dialog", { name: "确认传送" });
  await expect(dialog).toBeVisible();
  await expect(dialog).toContainText(`${ZEPAN_COST} 灵石`);
  await dialog.getByRole("button", { name: "传送" }).click();
  await expect.poll(mapName, { timeout: MAP_SWITCH_MS }).toBe("黑水泽");
  await expect.poll(stones, { timeout: 10_000, message: "到达后扣 71 灵石" }).toBe(before - ZEPAN_COST);
  // 深泽：营地干地上与深泽里各点地走 6 米，比实际快慢（02_requirements 深泽减速，玩家看得到的结果）。
  await page.waitForTimeout(1_500);
  const dry = await measureSpeed(BS_WAYSTONE_NEAR);
  await walkLine(page, BOG_POINT, { arriveM: 2, timeoutMs: 120_000 });
  await page.waitForTimeout(1_000);
  const bog = await measureSpeed(BOG_EAST);
  test.info().annotations.push({ type: "bog-speed", description: `营地 ${dry.toFixed(2)} 米/秒 → 深泽 ${bog.toFixed(2)} 米/秒` });
  expect(bog, "深泽里移速应明显低于营地").toBeLessThan(dry * 0.9);
  test.info().annotations.push({ type: "skip-part", description: "玄蛇统领毒域持续掉血：精英在筑基档，新号炼气初期打不了，等 GM 设节点（GM 钥匙授权）" });
});
test.skip("18 炼气圆满突破筑基（GM 给修为，" + GM_PENDING + "）", () => undefined);
test.skip("19 断网 5 秒资产不变（见 p2/1-asset-once 最后一条）", () => undefined);
test.skip("20 一键跳过教学、删除与恢复角色、设置跨设备（见 p2/6-playtest-roster）", () => undefined);
