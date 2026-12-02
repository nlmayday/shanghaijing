// 部署后真服务端上的新界面截图（总指挥 2026-12-02 要求每次换界面部署后交）：登录、选角、建角、游戏内，
// 1920×1080 与 1280×720 各一张。只截图、不改角色数据：建角页只打开看，不提交。截图写到 reports/e2e/（不进 git）。
import { expect, test, type Page } from "@playwright/test";
import { account } from "./accounts";
import { shot, VIEWPORTS } from "./shots";
import { webBaseURL } from "./targets";
import { ensureAlive, ensureCharacter } from "./world-entry";

test.use({ baseURL: webBaseURL() });

const ROLE = "wire";
const ROSTER = '[data-screen="UI-ROLE-001"]';
const CREATE = '[data-screen="UI-ROLE-002"]';

async function loginToRoster(page: Page, accountName: string, password: string): Promise<void> {
  await page.getByLabel("账号名").fill(accountName);
  await page.getByLabel("密码", { exact: true }).fill(password);
  await page.getByRole("button", { name: "进入游戏" }).click();
  const takeover = page.getByRole("button", { name: "确认顶号" });
  await expect(takeover.or(page.locator(ROSTER))).toBeVisible();
  if (await takeover.isVisible()) await takeover.click();
  await expect(page.locator(ROSTER)).toBeVisible();
}

for (const vp of VIEWPORTS) {
  test(`真服务端新界面：登录、选角、建角、游戏内（${vp.tag}）`, async ({ page, request }) => {
    test.setTimeout(120_000);
    await page.setViewportSize(vp.size);
    await ensureCharacter(request, ROLE);
    const c = await account(request, ROLE);
    await page.goto("/");
    await expect(page.getByLabel("账号名")).toBeVisible();
    await shot(page, `real-login-${vp.tag}`);
    await loginToRoster(page, c.accountName, c.password);
    await shot(page, `real-roster-${vp.tag}`);
    await page.getByRole("button", { name: "创建角色" }).first().click();
    await expect(page.locator(CREATE)).toBeVisible();
    await shot(page, `real-create-${vp.tag}`);
    await page.keyboard.press("Escape");
    await expect(page.locator(ROSTER)).toBeVisible();
    await page.getByRole("button", { name: "进入游戏" }).first().click();
    await expect(page.getByTestId("hud")).toBeVisible({ timeout: 30_000 });
    await ensureAlive(page);
    // 鼠标移到屏幕角落，免得悬停提示留在截图里。
    await page.mouse.move(5, 5);
    await page.waitForTimeout(1_500);
    await shot(page, `real-world-${vp.tag}`);
  });
}
