// 真实角色进世界（e2e 共用）：确保固定账号有一个剑修角色，登录、选角、进入世界；可选打开调试面板读坐标。
// 账号见 accounts.ts（固定账号，避免注册限流）。
import { expect, type APIRequestContext, type Page } from "@playwright/test";
import { account, apiToken, call, randomHanName } from "./accounts";

export async function ensureCharacter(request: APIRequestContext, role: string): Promise<void> {
  const token = await apiToken(request, role);
  const list = await call(request, "ListCharacters", {}, token);
  if (Array.isArray(list.json["characters"]) && list.json["characters"].length > 0) return;
  const r = await call(request, "CreateCharacter", { requestId: `e2e-${role}-${Date.now()}`, name: randomHanName(), classId: "qmj", appearance: { presetId: "default" } }, token);
  expect(r.status, `建角失败：${JSON.stringify(r.json)}`).toBe(200);
}

export async function enterWorld(page: Page, request: APIRequestContext, role: string, opts: { readonly openDebug: boolean }): Promise<void> {
  const c = await account(request, role);
  await page.goto("/");
  await page.getByLabel("账号名").fill(c.accountName);
  await page.getByLabel("密码", { exact: true }).fill(c.password);
  await page.getByRole("button", { name: "进入游戏" }).click();
  const takeover = page.getByRole("button", { name: "确认顶号" });
  const roster = page.locator('[data-screen="UI-ROLE-001"]');
  await expect(takeover.or(roster)).toBeVisible();
  if (await takeover.isVisible()) await takeover.click();
  await page.getByRole("button", { name: "进入世界" }).first().click();
  await expect(page.getByTestId("hud")).toBeVisible({ timeout: 30_000 });
  await ensureAlive(page);
  if (!opts.openDebug) return;
  await page.keyboard.press("Control+Backquote");
  await expect(page.getByTestId("world-debug")).toBeVisible();
}

/**
 * 进世界后若角色是倒下的（上次运行被怪打死、试炼凶傀附近等），先点“复活”并等到活着再继续；活着时什么也不做。
 * 死亡界面的内容由第 14 步单独断言，这里只负责把角色恢复到可操作状态。
 */
export async function ensureAlive(page: Page, timeoutMs = 20_000): Promise<void> {
  const self = page.getByTestId("hud-self");
  await expect(self).toHaveAttribute("data-alive", /true|false/u, { timeout: timeoutMs });
  if ((await self.getAttribute("data-alive")) === "true") return;
  const respawn = page.getByRole("button", { name: "复活" });
  await expect(respawn).toBeEnabled({ timeout: timeoutMs });
  await respawn.click();
  await expect(self).toHaveAttribute("data-alive", "true", { timeout: timeoutMs });
}
