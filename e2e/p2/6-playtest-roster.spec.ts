// P2-C16 试玩清单第 20 步（docs/tasks/P2/README.md“试玩清单”）：第二个角色的一键跳过教学、删除与 7 日回收期、恢复回原槽位、
// 账号设置换设备仍在。删除每个账号 30 日内只有 3 次（account/deletion.yaml），所以每次跑都注册一个新账号（注册每 IP 每小时 10 个）。
// 资产结果读服务端下发的视图（window.__shjAsset），不只看界面。
import { expect, test, type APIRequestContext, type Browser, type BrowserContext, type Page } from "@playwright/test";
import { account, apiToken, call, freshAccount, randomHanName } from "../tests/accounts";
import { LOCAL_DIST_LAUNCH_ARGS, localDistDir, serveLocalDist } from "../tests/local-dist";
import { webBaseURL } from "../tests/targets";
import { playTutorial } from "../tests/tutorial-run";

test.use({ baseURL: webBaseURL(), viewport: { width: 1920, height: 1080 }, ...(localDistDir() === null ? {} : { launchOptions: { args: [...LOCAL_DIST_LAUNCH_ARGS] } }) });
test.describe.configure({ mode: "serial" });

const ROLE = "p2-roster";
/** 回收期（account/deletion.yaml recycle_days）。剩余时间向上取整：刚删完显示“7 天 0 小时 0 分”，过一分钟起是“6 天 23 小时 …”，两者都算对（总指挥 2026-12-30）。 */
const RECYCLE_LEFT = /剩余 (?:6 天 23 小时|7 天 0 小时 0 分)/u;
const ROSTER = '[data-screen="UI-ROLE-001"]';

interface Snapshot {
  readonly wallets: readonly { readonly currencyId: string; readonly balance: string }[];
  readonly holdings?: readonly { readonly templateId: string; readonly amount: number }[];
}
const snapshot = (p: Page): Promise<Snapshot> => p.evaluate(() => (window as unknown as { __shjAsset: { snapshot(): Snapshot } }).__shjAsset.snapshot());
const wallet = async (p: Page): Promise<string> => JSON.stringify((await snapshot(p)).wallets.map((w) => [w.currencyId.toLowerCase(), w.balance]).sort());
const items = async (p: Page): Promise<number> => ((await snapshot(p)).holdings ?? []).reduce((n, h) => n + h.amount, 0);

let ctx: BrowserContext;
let page: Page;

async function login(p: Page, request: APIRequestContext): Promise<void> {
  const c = await account(request, ROLE);
  await p.goto("/");
  await p.getByLabel("账号名").fill(c.accountName);
  await p.getByLabel("密码", { exact: true }).fill(c.password);
  await p.getByRole("button", { name: "进入游戏" }).click();
  const takeover = p.getByRole("button", { name: "确认顶号" });
  await expect(takeover.or(p.locator(ROSTER))).toBeVisible({ timeout: 20_000 });
  if (await takeover.isVisible()) throw new Error("出现顶号确认：脚本不点确认顶号");
}
const cards = (p: Page) => p.locator("[data-testid^='role-card-']");
const cardIds = async (p: Page): Promise<readonly string[]> => cards(p).evaluateAll((els) => els.map((e) => e.getAttribute("data-testid") ?? ""));
async function enterSelected(p: Page): Promise<void> {
  await p.getByRole("button", { name: "进入游戏" }).first().click();
  await expect(p.getByTestId("hud-self")).toBeVisible({ timeout: 30_000 });
}
async function backToRoster(p: Page): Promise<void> {
  // Esc 先关开着的窗口（教学结束时可能有对话或任务窗口），没有窗口了才开系统菜单。
  const menu = p.getByTestId("system-menu");
  for (let i = 0; i < 4 && !(await menu.isVisible()); i += 1) {
    await p.keyboard.press("Escape");
    await p.waitForTimeout(500);
  }
  await expect(menu).toBeVisible();
  await menu.getByRole("button", { name: "返回角色选择" }).click();
  await expect(p.locator(ROSTER)).toBeVisible({ timeout: 30_000 });
}
async function openSettingsControls(p: Page): Promise<void> {
  await p.getByTestId("hud-sys-settings").click();
  await p.getByRole("tab", { name: /操作/u }).click();
}
const autoAttack = (p: Page) => p.locator("[data-setting='auto_attack']").getByRole("checkbox");

test.beforeAll(async ({ browser }: { browser: Browser }) => {
  ctx = await browser.newContext({ baseURL: webBaseURL(), viewport: { width: 1920, height: 1080 } });
  await serveLocalDist(ctx);
  page = await ctx.newPage();
});
test.afterAll(async () => {
  await ctx.close();
});

test("20 再建一个角色：一键跳过教学只得到与教学等同的绑定武器；删除（输入角色名）显示 7 日回收期，恢复回原槽位；自动普攻设置换设备仍在", async ({ browser, request }) => {
  test.setTimeout(900_000);
  // 先有一个走完教学的角色（一键跳过只给“本账号已有角色完成过新手教学”的新角色）。
  await freshAccount(request, ROLE);
  const token = await apiToken(request, ROLE);
  const r = await call(request, "CreateCharacter", { requestId: `e2e-${ROLE}-${Date.now()}`, name: randomHanName(), classId: "qmj", appearance: { presetId: "default" } }, token);
  expect(r.status, `建角失败：${JSON.stringify(r.json)}`).toBe(200);
  await login(page, request);
  await enterSelected(page);
  await playTutorial(page);
  await backToRoster(page);

  // 再建一个角色。
  const before = await cardIds(page);
  await page.getByRole("button", { name: "创建角色" }).first().click();
  const name = randomHanName();
  await page.getByLabel("角色名").fill(name);
  await page.getByRole("button", { name: "创建", exact: true }).click();
  await expect(page.locator(ROSTER)).toBeVisible({ timeout: 20_000 });
  await expect(cards(page)).toHaveCount(before.length + 1);
  const second = (await cardIds(page)).find((id) => !before.includes(id));
  expect(second, "新角色卡").toBeDefined();
  await page.getByTestId(second!).click();
  await enterSelected(page);

  // 一键跳过教学：确认框写明直接获得什么、不发放其他资源；跳过后只多一件物品，钱包不变。
  const skip = page.getByRole("button", { name: "一键跳过教学" });
  await expect(skip, "新角色应出现一键跳过教学").toBeVisible({ timeout: 15_000 });
  const wallet0 = await wallet(page);
  const items0 = await items(page);
  await skip.click();
  const dialog = page.getByRole("dialog", { name: "跳过新手教学" });
  await expect(dialog).toBeVisible();
  await expect(dialog).toContainText("不发放其他资源");
  await dialog.getByRole("button", { name: "确认跳过" }).click();
  await expect(skip).toBeHidden({ timeout: 15_000 });
  await expect.poll(() => items(page), { timeout: 15_000, message: "跳过后应多出教学同等的门派武器" }).toBe(items0 + 1);
  expect(await wallet(page), "跳过不发灵石等其他资源").toBe(wallet0);

  // 删除这个角色：输入角色名与账号密码；卡上显示回收期倒计时；恢复后回到原来的位置。
  await backToRoster(page);
  const order = await cardIds(page);
  await page.getByTestId(second!).click();
  await page.getByRole("button", { name: "删除角色" }).click();
  const del = page.getByRole("dialog");
  await expect(del.getByRole("textbox").first()).toBeVisible({ timeout: 15_000 });
  await del.getByRole("textbox").first().fill(name);
  await del.getByLabel("账号密码").fill((await account(request, ROLE)).password);
  await del.getByRole("button", { name: "确认删除" }).click();
  const recycle = page.getByTestId(`role-recycle-${second!.replace("role-card-", "")}`);
  await expect(recycle, "删除后卡上显示回收期").toBeVisible({ timeout: 20_000 });
  await expect(recycle).toContainText("回收期中");
  await expect(recycle).toContainText(RECYCLE_LEFT);
  await recycle.getByRole("button", { name: "恢复角色" }).click();
  await expect(recycle).toBeHidden({ timeout: 20_000 });
  expect(await cardIds(page), "恢复后回到原槽位").toEqual(order);

  // 设置里切“选中目标后自动普攻”，换一台设备（新的浏览器上下文）登录后仍是切过的值。
  await page.getByTestId(order[0]!).click();
  await enterSelected(page);
  await openSettingsControls(page);
  const was = await autoAttack(page).isChecked();
  await autoAttack(page).click();
  await expect(autoAttack(page)).toBeChecked({ checked: !was });
  // 账号项存服务端：等“同步中”标记消失再换设备。
  await expect(page.locator("[data-setting='auto_attack'] .settings-row__sync")).toHaveCount(0, { timeout: 10_000 });
  await page.keyboard.press("Escape");
  await ctx.close();
  ctx = await browser.newContext({ baseURL: webBaseURL(), viewport: { width: 1920, height: 1080 } });
  await serveLocalDist(ctx);
  page = await ctx.newPage();
  await login(page, request);
  await enterSelected(page);
  await openSettingsControls(page);
  await expect(autoAttack(page), "换设备后自动普攻仍是切过的值").toBeChecked({ checked: !was });
});
