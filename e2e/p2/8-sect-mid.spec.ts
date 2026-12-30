// P2-C16“四个门派各跑一遍建角到炼气中期”的短脚本。本阶段只有青冥剑宗可建（classes.yaml creatable_this_phase），
// 用后端建的专用测试号 bot_c16_0（ProvisionBotAccounts，is_test=true；总指挥 2026-12-31 确认）：
// 口令只在 var/bot/c16.json（不进 git，路径由 SHJ_C16_ACCOUNTS 给），脚本运行时读、不打印。
// 号里没有角色就建青冥剑宗角色；还在强制教学就走完；然后用 GM 设回炼气初期、给修为到阈值，核对炼气中期。
// 删除角色每账号 30 日 3 次，所以不每次删了重建：角色已在时直接用（建角流程由 4-playtest 第 1–3 步每次新号覆盖）。
import { existsSync, readFileSync } from "node:fs";
import { expect, test, type Page } from "@playwright/test";
import { randomHanName } from "../tests/accounts";
import { webBaseURL } from "../tests/targets";
import { playTutorial } from "../tests/tutorial-run";
import { ensureAlive } from "../tests/world-entry";
import { closeWindows, lockedSlot, openRealm } from "./realm-ui";
import { GM_KEY_MISSING, grantCultivation, hasGmKey, inspect, setNode } from "./gm";

test.use({ baseURL: webBaseURL(), viewport: { width: 1920, height: 1080 } });

const ROSTER = '[data-screen="UI-ROLE-001"]';
const SECT = "青冥剑宗";
const NODE_EARLY = 1;
const NODE_MID = 2;
/** realm/realm_nodes.yaml node_01.cultivation_required。 */
const NODE_01_REQUIRED = 1000;
const UI_MS = 15_000;
/** 建角加强制教学的预算（tutorial-run 五步各有上限）。 */
const BUDGET_MS = 900_000;

interface C16Account {
  readonly name: string;
  readonly password: string;
  readonly character_id: string;
}

function c16Account(): C16Account | null {
  const file = process.env["SHJ_C16_ACCOUNTS"] ?? "";
  if (file === "" || !existsSync(file)) return null;
  const list = (JSON.parse(readFileSync(file, "utf8")) as { accounts?: C16Account[] }).accounts ?? [];
  return list[0] ?? null;
}

async function login(page: Page, a: C16Account): Promise<void> {
  await page.goto("/");
  await page.getByLabel("账号名").fill(a.name);
  await page.getByLabel("密码", { exact: true }).fill(a.password);
  await page.getByRole("button", { name: "进入游戏" }).click();
  const takeover = page.getByRole("button", { name: "确认顶号" });
  await expect(takeover.or(page.locator(ROSTER))).toBeVisible({ timeout: 20_000 });
  if (await takeover.isVisible()) throw new Error(`${a.name} 正在线上，不顶号`);
}

/** 没有角色时建一个青冥剑宗角色（建角页的门派与名字）。 */
async function ensureSectCharacter(page: Page): Promise<void> {
  const cards = page.locator("[data-testid^='role-card-']");
  if ((await cards.count()) > 0) return;
  // 本阶段只有青冥剑宗可选，建角页默认就是它（create-character.spec 同样不点门派）。
  await page.getByRole("button", { name: "创建角色" }).first().click();
  await page.getByLabel("角色名").fill(randomHanName());
  await page.getByRole("button", { name: "创建", exact: true }).click();
  await expect(cards.first()).toBeVisible({ timeout: UI_MS });
}

test(`四门派建角到炼气中期：${SECT}（bot_c16_0）`, async ({ page, request }) => {
  test.skip(!hasGmKey(), GM_KEY_MISSING);
  const a = c16Account();
  test.skip(a === null, "没有 SHJ_C16_ACCOUNTS（后端建的 bot_c16_0 口令文件）");
  if (a === null) return;
  test.setTimeout(BUDGET_MS);
  await login(page, a);
  await ensureSectCharacter(page);
  const before = await inspect(request, a.character_id);
  expect(before.testAccount, "bot_c16_0 是测试号").toBe(true);
  await setNode(request, a.character_id, NODE_EARLY);

  await page.locator("[data-testid^='role-card-']").first().click();
  await page.getByRole("button", { name: "进入游戏" }).first().click();
  await expect(page.getByTestId("hud-self")).toBeVisible({ timeout: 30_000 });
  await ensureAlive(page);
  await playTutorial(page);

  await openRealm(page, "功法");
  await expect(lockedSlot(page, "炼气中期"), "炼气初期第二技能槽锁着（功法页装配栏）").toHaveCount(1, { timeout: UI_MS });
  await closeWindows(page);
  await grantCultivation(request, a.character_id, NODE_01_REQUIRED);
  await expect.poll(async () => (await inspect(request, a.character_id)).node, { timeout: UI_MS, message: "服务端节点到炼气中期" }).toBe(NODE_MID);
  await expect(page.getByTestId("hud-chat-list")).toContainText("境界提升：炼气中期", { timeout: UI_MS });
  await openRealm(page, "功法");
  await expect(lockedSlot(page, "炼气中期"), "第二技能槽开放").toHaveCount(0, { timeout: UI_MS });
});

const NOT_OPEN = "本阶段 creatable_this_phase=false，等 F 线";
for (const sect of ["镇岳武宗", "百草丹谷（丹修，清单第 1 步）", "万灵御宗"]) test.skip(`四门派建角到炼气中期：${sect}（${NOT_OPEN}）`, () => undefined);
