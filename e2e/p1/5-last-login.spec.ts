// 选角卡“最近登录”（总指挥 2026-12-01 专项验证）：角色进过世界后回到选角页，卡上显示真实时间而不是“尚未进入”。
// 用固定账号甲（前面的用例已经让它进过世界）。截图：选角页两种尺寸。
import { expect, test, type Browser } from "@playwright/test";
import { shot, VIEWPORTS } from "../tests/shots";
import { credentialsOf, enterFromRoster, loginUI, openDevice, ROLE_JIA, type Player } from "./players";

const DEVICE = "e2e-p1-jia-lastlogin";
const DATE = /\d{4}-\d{2}-\d{2} \d{2}:\d{2}/u;

async function roster(browser: Browser, request: Parameters<typeof credentialsOf>[0]): Promise<Player> {
  const p = await openDevice(browser, DEVICE);
  await p.page.goto("/");
  await loginUI(p, await credentialsOf(request, ROLE_JIA));
  await expect(p.page.locator('[data-screen="UI-ROLE-001"]')).toBeVisible();
  return p;
}

test("进过世界后回选角页：信息卡里“最近登录”是真实时间，不是“尚未进入”", async ({ browser, request }) => {
  test.setTimeout(90_000);
  const p = await roster(browser, request);
  // 选角页是“右侧列表 + 信息卡”，最近登录在信息卡里（默认选中最近登录的角色），不在列表行里。
  const card = p.page.getByTestId("role-info");
  // 先进一次世界再回来，保证这次登录写过“最近登录”。
  await enterFromRoster(p.page);
  await p.page.goto("/");
  await p.page.reload();
  await expect(p.page.locator('[data-screen="UI-ROLE-001"]')).toBeVisible({ timeout: 20_000 });
  await expect(card).toBeVisible();
  await expect(card).not.toContainText("尚未进入");
  await expect(card.getByText("最近登录")).toBeVisible();
  await expect(card).toContainText(DATE);
  for (const vp of VIEWPORTS) {
    await p.page.setViewportSize(vp.size);
    await shot(p.page, `p1-roster-last-login-${vp.tag}`);
  }
  await p.context.close();
});
