// 世界页整页刷新（2026-12-15 用户报：刷新后 NPC 和怪都不见了、背包点不动）：刷新会丢进入世界的交接，
// 不能掉进离线演示世界；登录会话有效时落在选角并选中刚才的角色，按回车重新进入，HUD 回来。
// 真实角色，账号见 accounts.ts 的“train”。还没部署的前端改动：设 SHJ_LOCAL_DIST=web/dist，见 local-dist.ts。
import { expect, test } from "@playwright/test";
import { LOCAL_DIST_LAUNCH_ARGS, localDistDir, serveLocalDist } from "./local-dist";
import { webBaseURL } from "./targets";
import { ensureCharacter, enterWorld } from "./world-entry";

test.use({ baseURL: webBaseURL(), ...(localDistDir() === null ? {} : { launchOptions: { args: [...LOCAL_DIST_LAUNCH_ARGS] } }) });

test("世界页整页刷新：不进演示世界，落在选角并选中刚才的角色，回车重新进入", async ({ page, context, request }) => {
  test.setTimeout(120_000);
  await serveLocalDist(context);
  await ensureCharacter(request, "train");
  await enterWorld(page, request, "train", { openDebug: false });
  const sockets: string[] = [];
  page.on("websocket", (ws) => sockets.push(ws.url()));
  await page.reload();
  const roster = page.locator('[data-screen="UI-ROLE-001"]');
  await expect(roster).toBeVisible({ timeout: 20_000 });
  expect(page.url()).not.toContain("#/world");
  await expect(page.getByTestId("hud")).toHaveCount(0);
  expect(sockets, "刷新后落在选角之前不应已连上世界").toEqual([]);
  await page.keyboard.press("Enter");
  await expect(page.getByTestId("hud")).toBeVisible({ timeout: 30_000 });
  expect(sockets.length).toBeGreaterThan(0);
});
