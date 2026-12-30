// P2-C16 试玩清单里靠 GM 加速的步骤（docs/tasks/P2/README.md“试玩清单”8、9、12、13、18；14、17 后半下一批）。
// 只用 GM 测试号 验收甲（c15-jia，testAccount=true）；口令 SHJ_GM_KEY 由后端注入，没有时整组跳过。
// 可重复跑：开头用 GM 把节点设回起点（SetTestRealmNode 允许降节点），背包里 GM 发的东西用正式丢弃命令清掉（总指挥 2026-12-31）。
// 资产与境界断言读服务端（GM 只读查询 InspectCharacter），界面只核对表现。不点确认顶号。
import { expect, test, type Page } from "@playwright/test";
import { webBaseURL } from "../tests/targets";
import { dist, hitTarget, monsterById, pickHostile, pickMonster, position, targetHp, walkTo, type Pos } from "../p1/world";
import { GM_KEY_MISSING, grantCultivation, grantStack, hasGmKey, inspect, inspectByName, setNode, setQuest } from "./gm";
import { aliveTemplate, castEnded, heavyCastOf, heavyMark, heavyOutcome, sidestep, waitPoll } from "./elite";
import { huntUntil } from "./hunt";
import { completeChain, QINGQIU_MAIN_TO_MQ104 } from "./quest-chain";
import { cultivationRequired, freeBagCapacity } from "./realm-config";
import { closeWindows, lockedSlot, openRealm, readyForStep } from "./realm-ui";
import { enterAsTester, JIA } from "./testers";

test.use({ baseURL: webBaseURL(), viewport: { width: 1920, height: 1080 } });
test.describe.configure({ mode: "serial" });

const NAME = JIA.name;
/** realm/realm_nodes.yaml：1 炼气初期、2 炼气中期（slot.active_2、qmj_a2）、3 炼气后期（slot.active_3、manual.trial、qmj_s1、qmj_q1）。 */
const NODE_EARLY = 1;
const NODE_MID = 2;
const NODE_LATE = 3;
/** 炼气圆满；突破后是筑基初期（节点 5，背包第一次免费扩容）。 */
const NODE_FULL = 4;
/** node_01.cultivation_required：节点 1 修满这么多进节点 2。 */
const NODE_01_REQUIRED = 1000;
const SKILL_A2 = "御剑突进";
const SHALLOW = ["断岳", "剑气回环"] as const;
/** 青丘驿营地（陆沉舟站位 npc_qh_01_stand，安全区）与营地外的草谷（m101、m102 刷新点）。 */
const CAMP: Pos = { x: 25, y: 30 };
const GRASS: Pos = { x: 72, y: 52 };
const UI_MS = 15_000;
/** 精英点 EL-QH-1（spawn_groups.yaml qingqiu_elite，青丘妖卫 m104，刷新 4–8 分钟）与 MQ105（required_node 3）。 */
const ELITE_POINT: Pos = { x: 118, y: 72 };
const ELITE = "m104";
const MQ105 = "mq105";
const ELITE_WAIT_MS = 540_000;
const ELITE_FIGHT_MS = 360_000;
/** 走完前置主线（四次到营地 NPC 处交任务）的上限。 */
const CHAIN_MS = 300_000;
/** 吃一次重击后多久内应看到控制提示（UI-HUD 控制条 hud-control）。 */
const STUN_SEEN_MS = 3_000;
/** 妖卫的重击与它挂的眩晕（skills.yaml e01_m104 → e01_stun，status stun）。 */
const HEAVY_SKILL = "e01_m104";
const STUN_STATUS = "stun";
/** 没打中（贴身时扇形朝向偏了）最多再等几次重击。 */
const MAX_HEAVY_MISSES = 3;
/** 塞背包用的堆叠：item_templates.yaml item_hp_potion_t1（BAG，单格 99）。开跑前与跑完都把它整堆丢掉，起点是背包里没有它。 */
const FILLER = "item_hp_potion_t1";
const FILLER_STACK = 99;
/** 打到自己的掉落为止的上限（掉落是概率事件）。 */
const DROP_HUNT_MS = 480_000;
/** 第 8 步只打的怪：草谷带的狐灵（m101）；山魈（m102）炼气初期打不过。 */
const PREY = ["m101"] as const;
const PREY_RADIUS_M = 25;
const MAX_DEATHS = 2;
/** 背包满时看掉落还在、倒计时在走：隔这么久再读一次剩余秒数。 */
const COUNTDOWN_GAP_MS = 3_000;
/** 看倒计时期间离掉落出现时的站位超过这么远就走回去（米）。 */
const SPOT_DRIFT_M = 0.5;

interface ProbeHolding { readonly id: string; readonly templateId: string; readonly location: string; readonly discardable?: boolean; readonly questItem?: boolean }
interface ProbeSnap { readonly containers: readonly { readonly kind: string; readonly capacity: number }[]; readonly holdings: readonly ProbeHolding[] }
const snap = (): Promise<ProbeSnap> => page.evaluate(() => (window as unknown as { __shjAsset: { snapshot(): ProbeSnap } }).__shjAsset.snapshot());
/** 占普通背包格的：位置 BAG 且不是任务物品（任务物品在任务背包里，位置同样记 BAG）。 */
const inBag = (h: ProbeHolding): boolean => h.location === "BAG" && h.questItem !== true;

async function bagUse(): Promise<{ used: number; capacity: number }> {
  const s = await snap();
  return { used: s.holdings.filter(inBag).length, capacity: s.containers.find((c) => c.kind === "BAG")?.capacity ?? 0 };
}

/** 丢掉背包里符合条件的物品（正式的丢弃命令，开发探针 __shjAsset.discard；锁定等丢不掉的跳过）。 */
async function discardFromBag(pick: (h: ProbeHolding) => boolean): Promise<void> {
  for (const h of (await snap()).holdings.filter((x) => inBag(x) && pick(x))) {
    const sent = await page.evaluate((id) => (window as unknown as { __shjAsset: { discard(id: string): string | null } }).__shjAsset.discard(id), h.id);
    if (sent === null) continue;
    await expect.poll(async () => (await snap()).holdings.some((x) => x.id === h.id), { timeout: UI_MS, message: `丢弃 ${h.id}` }).toBe(false);
  }
}

/** 第 8 步开头清空背包（测试号）：背包里已有没堆满的同类材料时，满包也能把掉落叠进去，等不到“留在地上”（后端 2026-12-31 实跑捡进了青石砂）。
 * 只丢能丢的：任务物品在任务背包里（位置同样记 BAG）、锁定的，按设计丢不掉，也不占普通格。 */
const clearBag = (): Promise<void> => discardFromBag((h) => h.discardable === true);

/** 把背包里的塞包堆叠整堆丢掉。 */
async function clearFiller(): Promise<void> {
  for (const h of (await snap()).holdings.filter((x) => inBag(x) && x.templateId === FILLER)) {
    await page.evaluate((id) => (window as unknown as { __shjAsset: { discard(id: string): string | null } }).__shjAsset.discard(id), h.id);
    await expect.poll(async () => (await snap()).holdings.some((x) => x.id === h.id), { timeout: UI_MS, message: `丢弃 ${h.id}` }).toBe(false);
  }
}

let page: Page;
let characterId = "";

test.beforeAll(async ({ browser, request }) => {
  test.skip(!hasGmKey(), GM_KEY_MISSING);
  test.setTimeout(180_000);
  characterId = (await inspectByName(request, NAME)).characterId;
  // 起点：炼气初期（在选角之前设，进世界时快照就是起点）。
  await setNode(request, characterId, NODE_EARLY);
  page = await browser.newPage();
  await enterAsTester(page, JIA);
});

test.afterAll(async () => {
  await page?.close();
});

test("8 背包满时走到自己的掉落旁：提示背包已满，掉落留在地上继续倒计时", async ({ request }) => {
  test.setTimeout(DROP_HUNT_MS + 240_000);
  await clearBag();
  try {
    const { used, capacity } = await bagUse();
    expect(capacity, "背包容量来自服务端视图").toBeGreaterThan(0);
    if (capacity > used) await grantStack(request, characterId, FILLER, (capacity - used) * FILLER_STACK);
    await expect.poll(async () => (await bagUse()).used, { timeout: UI_MS, message: "背包塞满" }).toBe(capacity);

    await walkTo(page, GRASS, { arriveM: 4, timeoutMs: 180_000 });
    const mine = page.locator("[data-testid^='loot-row-'][data-owner='self']");
    // 只打狐灵：上一轮挑到山魈（m102）被打倒，之后空转到超时（后端 2026-12-31 实跑）。
    await huntUntil(page, async () => (await mine.count()) > 0, { area: GRASS, templates: PREY, radiusM: PREY_RADIUS_M, timeoutMs: DROP_HUNT_MS, maxDeaths: MAX_DEATHS });
    // 拾取列表只列身边 3 米内的掉落（loot-config nearbyM）。掉落出现时就在脚边：记下这个位置，取消目标不再追怪，
    // 等倒计时期间被怪拖开就走回来（后端 2026-12-31 实跑：掉落还在地上，人走开了，列表行不见）。
    const spot = await position(page);
    // 有目标才按 Esc 取消（没有目标时 Esc 打开系统菜单）。
    if ((await targetHp(page)) !== null) await page.keyboard.press("Escape");
    const row = mine.first();
    await expect(page.getByTestId("loot-bag-full"), "列表顶部提示背包已满").toContainText("背包已满");
    await expect(row).toHaveAttribute("data-blocked", "bag_full");
    const secondsOf = async (): Promise<number> => Number(/(\d+)/u.exec((await row.locator(".hud-loot__expire").textContent()) ?? "")?.[1] ?? Number.NaN);
    const t0 = await secondsOf();
    await page.waitForTimeout(COUNTDOWN_GAP_MS);
    if (dist(await position(page), spot) > SPOT_DRIFT_M) await walkTo(page, spot, { arriveM: SPOT_DRIFT_M, timeoutMs: 30_000 });
    await expect(row, "掉落没有消失").toBeVisible();
    expect(await secondsOf(), "倒计时继续").toBeLessThan(t0);
  } finally {
    // 炼气初期在草谷站着看倒计时会被山魈打倒：收尾复活、回营地，下一步从安全的地方开始。
    await readyForStep(page);
    await clearFiller();
    if (dist(await position(page), CAMP) > 3) await walkTo(page, CAMP, { timeoutMs: 180_000 });
  }
});

test("9 修为到阈值：弹出炼气中期，面板属性上升，第二技能槽与第二个核心技能解锁", async ({ request }) => {
  test.setTimeout(180_000);
  await readyForStep(page);
  expect((await inspect(request, characterId)).node, "起点是炼气初期").toBe(NODE_EARLY);
  await openRealm(page, "功法");
  await expect(lockedSlot(page, "炼气中期"), "炼气初期第二技能槽锁着（功法页装配栏）").toHaveCount(1, { timeout: UI_MS });
  await closeWindows(page);

  await grantCultivation(request, characterId, NODE_01_REQUIRED);
  await expect.poll(async () => (await inspect(request, characterId)).node, { timeout: UI_MS, message: "服务端节点到炼气中期" }).toBe(NODE_MID);
  await expect(page.getByTestId("hud-chat-list"), "聊天栏系统消息").toContainText("境界提升：炼气中期", { timeout: UI_MS });
  await expect(page.getByTestId("hud-exp-track")).toHaveAttribute("data-flash", "true");

  await openRealm(page, "境界");
  const notice = page.getByTestId("realm-node-up");
  await expect(notice).toContainText("境界提升：炼气中期", { timeout: UI_MS });
  const rises = await notice.locator(".realm__attr dd").allTextContents();
  expect(rises.length, "提升提示列出属性变化").toBeGreaterThan(0);
  const unlocks = await notice.locator(".realm__list li").allTextContents();
  expect(unlocks, "解锁第二个核心技能").toContain(SKILL_A2);
  expect(unlocks.filter((u) => /^[a-z0-9_.]+$/u.test(u)), "解锁项不显示原始 ID").toEqual([]);
  await closeWindows(page);
  await openRealm(page, "功法");
  await expect(lockedSlot(page, "炼气中期"), "第二技能槽开放").toHaveCount(0, { timeout: UI_MS });
  await closeWindows(page);
});

test("12 炼气后期：第三技能槽与两条功法浅层技能解锁；营地里切功法并装配，战斗中切换被拒", async ({ request }) => {
  test.setTimeout(420_000);
  await readyForStep(page);
  if (dist(await position(page), CAMP) > 3) await walkTo(page, CAMP, { timeoutMs: 120_000 });
  await setNode(request, characterId, NODE_LATE);
  await expect.poll(async () => (await inspect(request, characterId)).node, { timeout: UI_MS }).toBe(NODE_LATE);
  await openRealm(page, "功法");
  await expect(lockedSlot(page, "炼气后期"), "第三技能槽开放").toHaveCount(0, { timeout: UI_MS });
  const manuals = page.getByTestId("art-manual");
  await expect(manuals).toHaveCount(2, { timeout: UI_MS });
  for (const name of SHALLOW) await expect(page.locator(".arts__col--loadout, .arts__col").filter({ hasText: name }).first(), `浅层技能 ${name}`).toBeVisible();

  // 切到另一条功法：第一次免费（重复跑时已用过免费次数或在冷却，只记注释，不判失败）。
  const cost = (await page.getByTestId("art-switch-cost").textContent()) ?? "";
  const block = page.getByTestId("art-switch-block");
  if (cost.includes("本次切换免费") && !(await block.isVisible().catch(() => false))) {
    // 按功法名定位：“没有生效标记的那张”在切换后会指到原来生效的那张（后端 2026-12-31 实跑，切换其实成功了）。
    const otherName = ((await manuals.filter({ hasNot: page.locator(".arts__active") }).first().locator(".arts__manual-name").textContent()) ?? "").trim();
    expect(otherName, "另一条功法有名字").not.toBe("");
    const other = manuals.filter({ has: page.locator(".arts__manual-name", { hasText: otherName }) });
    await other.getByRole("button", { name: "切换为此功法" }).click();
    await page.getByRole("button", { name: "确认切换" }).click();
    await expect(other, `切换后 ${otherName} 生效`).toHaveAttribute("data-active", "true", { timeout: UI_MS });
  } else {
    // ISS-408 部署前 GM 降节点不重置功法状态，“第一次免费”只能验一次（总指挥 2026-12-31）；部署后每次开跑都是免费。
    test.info().annotations.push({ type: "skip-part", description: `首次免费切换已用过：${cost} ${(await block.textContent().catch(() => "")) ?? ""}` });
  }
  const save = page.getByRole("button", { name: "保存装配" });
  if (await save.isEnabled().catch(() => false)) await save.click();
  await closeWindows(page);

  // 出营地进战斗，再开功法页：切换按钮不可点，提示战斗中不能切换（战斗优先于“只能在安全区”，realm-model switchBlock）。
  await walkTo(page, GRASS, { timeoutMs: 180_000 });
  await pickHostile(page);
  await hitTarget(page, 60_000);
  await openRealm(page, "功法");
  await expect(page.getByTestId("art-switch-block"), "战斗中切换被拒").toContainText("战斗中不能切换", { timeout: 30_000 });
  await closeWindows(page);
});



test("13 精英青丘妖卫：抬手时有扇形预警，侧移躲开；故意吃一次被眩晕；妖卫死后 MQ105 两个目标完成", async ({ request }) => {
  test.setTimeout(ELITE_WAIT_MS + ELITE_FIGHT_MS + CHAIN_MS + 240_000);
  await readyForStep(page);
  expect((await inspect(request, characterId)).node, "MQ105 要炼气后期（第 12 步设好）").toBeGreaterThanOrEqual(NODE_LATE);
  // GM 设任务状态只走一条边：前置 mq101–mq104 没交完时 MQ105 不是 AVAILABLE，不能直接到 ACTIVE（后端 2026-12-31 实跑 QUEST_NOT_AVAILABLE）。
  await completeChain(page, request, characterId, "w01", QINGQIU_MAIN_TO_MQ104);
  const mq105 = (await inspect(request, characterId)).quests.get(MQ105) ?? "";
  if (/COMPLETABLE$/u.test(mq105)) test.info().annotations.push({ type: "skip-part", description: "MQ105 上一轮已经完成目标（主线不能放弃重接）：本轮只验预警、躲避与眩晕" });
  else if (!/ACTIVE$/u.test(mq105)) await setQuest(request, characterId, MQ105, "ACTIVE");
  await walkTo(page, ELITE_POINT, { arriveM: 6, timeoutMs: 240_000 });
  await expect.poll(async () => (await aliveTemplate(page, ELITE)) !== undefined, { timeout: ELITE_WAIT_MS, intervals: [5_000], message: "精英点等到青丘妖卫" }).toBe(true);
  const elite = await aliveTemplate(page, ELITE);
  if (elite === undefined) return;

  let dodged = false;
  let stunned = false;
  let heavyMisses = 0;
  const shapes: string[] = [];
  const end = Date.now() + ELITE_FIGHT_MS;
  while (Date.now() < end && (await monsterById(page, elite.id))?.alive === true) {
    const cast = await heavyCastOf(page, elite.id);
    if (cast?.shape) {
      shapes.push(cast.shape.kind);
      if (!dodged) {
        await sidestep(page, cast.shape);
        dodged = true;
      } else if (!stunned) {
        // 先按服务端事件分清打没打中、挂没挂上眩晕，再看 HUD（总指挥 2026-12-31）；站着不动，不按普攻（普攻会走位）。
        if ((await targetHp(page)) !== null) await page.keyboard.press("Escape");
        const since = await heavyMark(page);
        const hud = expect.poll(async () => page.getByTestId("hud-control").isVisible(), { timeout: cast.windupRemainingMs + STUN_SEEN_MS, intervals: [50] }).toBe(true).then(() => true, () => false);
        const out = await heavyOutcome(page, HEAVY_SKILL, STUN_STATUS, since, cast.windupRemainingMs + STUN_SEEN_MS);
        const hudSeen = await hud;
        const facts = `重击伤害 ${out.hit === null ? "无" : `tick ${out.hit.tick} ${out.hit.hpDamage}`}；眩晕 ${out.noEffectLog ? "（部署的版本没有状态记录）" : out.stun === null ? "无" : `tick ${out.stun.tick} 到期 ${out.stun.expiresAtUnixMs}`}；HUD 失控提示 ${hudSeen ? "出现过" : "没出现"}`;
        test.info().annotations.push({ type: "heavy", description: facts });
        if (out.hit === null) {
          heavyMisses += 1;
          expect(heavyMisses, `重击连续 ${MAX_HEAVY_MISSES} 次没打中：${facts}`).toBeLessThan(MAX_HEAVY_MISSES);
        } else {
          expect(out.noEffectLog || out.stun !== null, `重击打中了但没挂上眩晕：${facts}`).toBe(true);
          expect(hudSeen, `挂上了眩晕但 HUD 没显示失控提示：${facts}`).toBe(true);
          stunned = true;
        }
      }
      await castEnded(page, elite.id);
      continue;
    }
    await pickMonster(page, elite.id).catch(() => undefined);
    await page.keyboard.press("Space");
    await waitPoll(page);
  }
  expect(shapes.length, "妖卫放过带预警的重击").toBeGreaterThan(0);
  expect(shapes[0], "重击预警是扇形").toBe("SECTOR");
  expect(dodged && stunned, "躲过一次、吃过一次").toBe(true);
  await expect.poll(async () => (await inspect(request, characterId)).quests.get(MQ105) ?? "", { timeout: UI_MS, message: "MQ105 两个目标都完成" }).toMatch(/COMPLETABLE$/u);
});


test("18 炼气圆满突破筑基：GM 给满修为，境界页点突破；进筑基初期，背包容量等于配置里节点 5 的值", async ({ request }) => {
  test.setTimeout(300_000);
  await readyForStep(page);
  if (dist(await position(page), CAMP) > 3) await walkTo(page, CAMP, { timeoutMs: 240_000 });
  // 节点 1–4 的免费容量相同（背包规则 bag.breakthrough_nodes_count 从 5 起），在线设节点不用重进地图刷新容量视图（后端 2026-12-31）。
  await setNode(request, characterId, NODE_FULL);
  await expect.poll(async () => (await inspect(request, characterId)).node, { timeout: UI_MS }).toBe(NODE_FULL);
  await expect.poll(async () => (await bagUse()).capacity, { timeout: UI_MS, message: "炼气圆满的背包容量" }).toBe(freeBagCapacity(NODE_FULL));
  try {
    await grantCultivation(request, characterId, cultivationRequired(NODE_FULL));
    await openRealm(page, "境界");
    const breakthrough = page.getByRole("button", { name: "突破", exact: true });
    await expect(breakthrough, "修为满后突破可点").toBeEnabled({ timeout: UI_MS });
    await breakthrough.click();
    await expect.poll(async () => (await inspect(request, characterId)).node, { timeout: UI_MS, message: "服务端节点到筑基初期" }).toBe(NODE_FULL + 1);
    await expect(page.getByTestId("hud-chat-list"), "聊天栏系统消息").toContainText("境界提升：筑基初期", { timeout: UI_MS });
    await expect.poll(async () => (await bagUse()).capacity, { timeout: UI_MS, message: "容量 = 当前节点在配置里的值（测试号没有付费扩展）" }).toBe(freeBagCapacity(NODE_FULL + 1));
  } finally {
    // 下一轮开头 GM 设回节点 1 时容量缩回去，缩容外的格子里有东西会被拒（ISS-408）：整理背包，物品挪到前面。
    await clearFiller();
    await page.evaluate(() => (window as unknown as { __shjAsset: { sortBag(): string | null } }).__shjAsset.sortBag());
    await closeWindows(page);
  }
});

// 四个门派各跑一遍“建角到炼气中期”见 p2/8-sect-mid（青冥剑宗用测试号 bot_c16_0，其余三派跳过）。
