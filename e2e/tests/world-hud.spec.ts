// 世界页 HUD（用户第二轮试玩）：点或拖 HUD 的任何一格都不能穿透成点地或摇杆，角色不动；
// “返回首页”只在调试面板里；HUD 在两种尺寸各截一张图到 reports/e2e/。用开发构建的模拟世界（不需要账号）。
import { expect, test, type Page } from "@playwright/test";
import { shot, VIEWPORTS } from "./shots";
import { webBaseURL } from "./targets";

test.use({ baseURL: webBaseURL() });

/** 每一格：小地图、目标框、自身状态、技能区（普攻）、网络与设置按钮、目标切换按钮。 */
const HUD_SLOTS = ["minimap", "target", "self", "skill-basic", "net", "settings", "target-cycle"] as const;
const SETTLE_MS = 1_200;
const DRAG_PX = 60;
const HOLD_MS = 1_200;

interface Pos {
  readonly x: number;
  readonly y: number;
}

async function position(page: Page): Promise<Pos> {
  const debug = page.getByTestId("world-debug");
  return { x: Number(await debug.getAttribute("data-x")), y: Number(await debug.getAttribute("data-y")) };
}

/** 打开模拟世界（无怪，免得普攻与切目标引出追击），等角色落定。 */
async function openWorld(page: Page): Promise<Pos> {
  await page.goto("/#/world?units=0&debug=1");
  await expect(page.getByTestId("hud")).toBeVisible({ timeout: 20_000 });
  const debug = page.getByTestId("world-debug");
  await expect(debug).not.toHaveAttribute("data-x", "0.00", { timeout: 20_000 });
  let last = await position(page);
  await expect
    .poll(async () => {
      const p = await position(page);
      const still = p.x === last.x && p.y === last.y;
      last = p;
      return still;
    }, { timeout: 10_000 })
    .toBe(true);
  return last;
}

async function slotCenter(page: Page, id: string): Promise<Pos> {
  const box = await page.getByTestId(`hud-slot-${id}`).boundingBox();
  if (box === null) throw new Error(`HUD 格 ${id} 不可见`);
  return { x: box.x + box.width / 2, y: box.y + box.height / 2 };
}

async function expectStill(page: Page, from: Pos, what: string): Promise<void> {
  await page.waitForTimeout(SETTLE_MS);
  expect(await position(page), `${what}：角色不应移动`).toEqual(from);
}

test("1280×720 鼠标点 HUD 每一格：不穿透成点地，角色不动", async ({ page }) => {
  await page.setViewportSize(VIEWPORTS[1].size);
  const from = await openWorld(page);
  for (const id of HUD_SLOTS) {
    const c = await slotCenter(page, id);
    await page.mouse.click(c.x, c.y);
    await expectStill(page, from, `点 ${id}`);
  }
});

test.describe("触屏", () => {
  test.use({ hasTouch: true, isMobile: true, viewport: { width: 844, height: 390 } });

  test("844×390 在 HUD 每一格上按下并拖动：不穿透成摇杆，角色不动", async ({ page }) => {
    const from = await openWorld(page);
    const cdp = await page.context().newCDPSession(page);
    const touch = (type: "touchStart" | "touchMove" | "touchEnd", x: number, y: number) =>
      cdp.send("Input.dispatchTouchEvent", { type, touchPoints: type === "touchEnd" ? [] : [{ x, y, id: 1 }] });
    for (const id of HUD_SLOTS) {
      const c = await slotCenter(page, id);
      await touch("touchStart", c.x, c.y);
      for (let i = 1; i <= 6; i++) await touch("touchMove", c.x + (DRAG_PX * i) / 6, c.y);
      await page.waitForTimeout(HOLD_MS);
      await touch("touchEnd", c.x + DRAG_PX, c.y);
      await expectStill(page, from, `拖 ${id}`);
    }
  });
});

test("“返回首页”是开发遗留：正式界面没有，只在调试面板里", async ({ page }) => {
  await page.setViewportSize(VIEWPORTS[0].size);
  await page.goto("/#/world?units=0");
  await expect(page.getByTestId("hud")).toBeVisible({ timeout: 20_000 });
  await expect(page.getByRole("link", { name: "返回首页" })).toHaveCount(0);
  await page.keyboard.press("Control+Backquote");
  await expect(page.getByTestId("world-debug").getByRole("link", { name: "返回首页" })).toBeVisible();
});

test("世界页 HUD 截图：1920×1080 与 1280×720", async ({ page }) => {
  for (const vp of VIEWPORTS) {
    await page.setViewportSize(vp.size);
    await page.goto("/#/world?units=10");
    await expect(page.getByTestId("hud")).toBeVisible({ timeout: 20_000 });
    await expect(page.getByTestId("hud-minimap")).toBeVisible();
    await page.waitForTimeout(SETTLE_MS);
    await shot(page, `world-hud-${vp.tag}`);
  }
});
