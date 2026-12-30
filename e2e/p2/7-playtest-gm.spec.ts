// P2-C16 试玩清单里靠 GM 加速的步骤（docs/tasks/P2/README.md“试玩清单”9、12；8、13、14、17 后半、18 下一批）。
// 只用 GM 测试号 验收甲（c15-jia，testAccount=true）；口令 SHJ_GM_KEY 由后端注入，没有时整组跳过。
// 可重复跑：开头用 GM 把节点设回起点（SetTestRealmNode 允许降节点），背包里 GM 发的东西用正式丢弃命令清掉（总指挥 2026-12-31）。
// 资产与境界断言读服务端（GM 只读查询 InspectCharacter），界面只核对表现。不点确认顶号。
import { existsSync, readFileSync } from "node:fs";
import { expect, test, type Page } from "@playwright/test";
import { webBaseURL } from "../tests/targets";
import { ensureAlive } from "../tests/world-entry";
import { dist, hitTarget, pickHostile, position, walkTo, type Pos } from "../p1/world";
import { GM_KEY_MISSING, grantCultivation, hasGmKey, inspect, inspectByName, setNode } from "./gm";

test.use({ baseURL: webBaseURL(), viewport: { width: 1920, height: 1080 } });
test.describe.configure({ mode: "serial" });

const ROLE = "c15-jia";
const NAME = "验收甲";
const ROSTER = '[data-screen="UI-ROLE-001"]';
/** realm/realm_nodes.yaml：1 炼气初期、2 炼气中期（slot.active_2、qmj_a2）、3 炼气后期（slot.active_3、manual.trial、qmj_s1、qmj_q1）。 */
const NODE_EARLY = 1;
const NODE_MID = 2;
const NODE_LATE = 3;
/** node_01.cultivation_required：节点 1 修满这么多进节点 2。 */
const NODE_01_REQUIRED = 1000;
const SKILL_A2 = "御剑突进";
const SHALLOW = ["断岳", "剑气回环"] as const;
/** 青丘驿营地（陆沉舟站位 npc_qh_01_stand，安全区）与营地外的草谷（m101、m102 刷新点）。 */
const CAMP: Pos = { x: 25, y: 30 };
const GRASS: Pos = { x: 72, y: 52 };
const UI_MS = 15_000;

let page: Page;
let characterId = "";

/** 只用账号文件里已有的 c15-jia：不能让 accounts.ts 顺手注册一个新号（新号不是测试号）。 */
function knownCredentials(): { accountName: string; password: string } | null {
  const file = process.env["SHJ_E2E_ACCOUNTS"] ?? "";
  if (file === "" || !existsSync(file)) return null;
  const entry = (JSON.parse(readFileSync(file, "utf8")) as Record<string, { accountName?: string; password?: string }>)[ROLE];
  return entry?.accountName && entry.password ? { accountName: entry.accountName, password: entry.password } : null;
}

async function enterAsTester(p: Page): Promise<void> {
  const c = knownCredentials();
  if (c === null) throw new Error(`账号文件里没有 ${ROLE}（设 SHJ_E2E_ACCOUNTS）`);
  await p.goto("/");
  await p.getByLabel("账号名").fill(c.accountName);
  await p.getByLabel("密码", { exact: true }).fill(c.password);
  await p.getByRole("button", { name: "进入游戏" }).click();
  const takeover = p.getByRole("button", { name: "确认顶号" });
  await expect(takeover.or(p.locator(ROSTER))).toBeVisible({ timeout: 20_000 });
  if (await takeover.isVisible()) throw new Error(`${ROLE} 正在线上，不顶号`);
  await p.locator("[data-testid^='role-card-']", { hasText: NAME }).first().click();
  await p.getByRole("button", { name: "进入游戏" }).first().click();
  await expect(p.getByTestId("hud-self")).toBeVisible({ timeout: 30_000 });
  const revive = p.getByRole("button", { name: "复活" });
  if (await revive.isVisible().catch(() => false)) await revive.click();
  await ensureAlive(p);
}

async function openRealm(tab: "境界" | "功法"): Promise<void> {
  // 境界窗口的两个页签（UI-REALM-001 的 data-screen 只在境界页签上，按页签判断窗口开着没有）。
  const tabEl = page.getByRole("tab", { name: tab, exact: true });
  if (!(await tabEl.isVisible().catch(() => false))) await page.keyboard.press("KeyK");
  await expect(tabEl).toBeVisible({ timeout: UI_MS });
  await tabEl.click();
}

async function closeWindows(): Promise<void> {
  for (let i = 0; i < 4 && (await page.locator(".ui-window, [role='dialog']").count()) > 0; i += 1) await page.keyboard.press("Escape");
}

test.beforeAll(async ({ browser, request }) => {
  test.skip(!hasGmKey(), GM_KEY_MISSING);
  test.setTimeout(180_000);
  characterId = (await inspectByName(request, NAME)).characterId;
  // 起点：炼气初期（在选角之前设，进世界时快照就是起点）。
  await setNode(request, characterId, NODE_EARLY);
  page = await browser.newPage();
  await enterAsTester(page);
});

test.afterAll(async () => {
  await page?.close();
});

test("9 修为到阈值：弹出炼气中期，面板属性上升，第二技能槽与第二个核心技能解锁", async ({ request }) => {
  test.setTimeout(180_000);
  expect((await inspect(request, characterId)).node, "起点是炼气初期").toBe(NODE_EARLY);
  await expect(page.getByTestId("skill-slot-empty-s2"), "炼气初期第二技能槽锁着").toHaveAttribute("data-state", "locked");

  await grantCultivation(request, characterId, NODE_01_REQUIRED);
  await expect.poll(async () => (await inspect(request, characterId)).node, { timeout: UI_MS, message: "服务端节点到炼气中期" }).toBe(NODE_MID);
  await expect(page.getByTestId("hud-chat-list"), "聊天栏系统消息").toContainText("境界提升：炼气中期", { timeout: UI_MS });
  await expect(page.getByTestId("hud-exp-track")).toHaveAttribute("data-flash", "true");

  await openRealm("境界");
  const notice = page.getByTestId("realm-node-up");
  await expect(notice).toContainText("境界提升：炼气中期", { timeout: UI_MS });
  const rises = await notice.locator(".realm__attr dd").allTextContents();
  expect(rises.length, "提升提示列出属性变化").toBeGreaterThan(0);
  const unlocks = await notice.locator(".realm__list li").allTextContents();
  expect(unlocks, "解锁第二个核心技能").toContain(SKILL_A2);
  expect(unlocks.filter((u) => /^[a-z0-9_.]+$/u.test(u)), "解锁项不显示原始 ID").toEqual([]);
  await closeWindows();
  await expect(page.getByTestId("skill-slot-empty-s2"), "第二技能槽不再是锁定空槽").toHaveCount(0, { timeout: UI_MS });
});

test("12 炼气后期：第三技能槽与两条功法浅层技能解锁；营地里切功法并装配，战斗中切换被拒", async ({ request }) => {
  test.setTimeout(420_000);
  await closeWindows();
  if (dist(await position(page), CAMP) > 3) await walkTo(page, CAMP, { timeoutMs: 120_000 });
  await setNode(request, characterId, NODE_LATE);
  await expect.poll(async () => (await inspect(request, characterId)).node, { timeout: UI_MS }).toBe(NODE_LATE);
  await expect(page.getByTestId("skill-slot-empty-s3"), "第三技能槽不再是锁定空槽").toHaveCount(0, { timeout: UI_MS });

  await openRealm("功法");
  const manuals = page.getByTestId("art-manual");
  await expect(manuals).toHaveCount(2, { timeout: UI_MS });
  for (const name of SHALLOW) await expect(page.locator(".arts__col--loadout, .arts__col").filter({ hasText: name }).first(), `浅层技能 ${name}`).toBeVisible();

  // 切到另一条功法：第一次免费（重复跑时已用过免费次数或在冷却，只记注释，不判失败）。
  const cost = (await page.getByTestId("art-switch-cost").textContent()) ?? "";
  const block = page.getByTestId("art-switch-block");
  if (cost.includes("本次切换免费") && !(await block.isVisible().catch(() => false))) {
    const other = manuals.filter({ hasNot: page.locator(".arts__active") }).first();
    await other.getByRole("button", { name: "切换为此功法" }).click();
    await page.getByRole("button", { name: "确认切换" }).click();
    await expect(other.locator(".arts__active"), "切换后另一条功法生效").toBeVisible({ timeout: UI_MS });
  } else {
    test.info().annotations.push({ type: "skip-part", description: `首次免费切换已用过：${cost} ${(await block.textContent().catch(() => "")) ?? ""}` });
  }
  const save = page.getByRole("button", { name: "保存装配" });
  if (await save.isEnabled().catch(() => false)) await save.click();
  await closeWindows();

  // 出营地进战斗，再开功法页：切换按钮不可点，提示战斗中不能切换（战斗优先于“只能在安全区”，realm-model switchBlock）。
  await walkTo(page, GRASS, { timeoutMs: 180_000 });
  await pickHostile(page);
  await hitTarget(page, 60_000);
  await openRealm("功法");
  await expect(page.getByTestId("art-switch-block"), "战斗中切换被拒").toContainText("战斗中不能切换", { timeout: 30_000 });
  await closeWindows();
});

// 四个门派各跑一遍“建角到炼气中期”：本阶段只有青冥剑宗可建，青冥剑宗这条由上面第 9 步在 GM 测试号上覆盖
// （新注册的号不是测试号，GM 写会被拒；新建测试号的方式等后端答复）。其余三派与清单第 1 步的丹修跳过（总指挥 2026-12-31）。
const NOT_OPEN = "本阶段 creatable_this_phase=false，等 F 线";
for (const sect of ["镇岳武宗", "百草丹谷（丹修，清单第 1 步）", "万灵御宗"]) test.skip(`四门派建角到炼气中期：${sect}（${NOT_OPEN}）`, () => undefined);
