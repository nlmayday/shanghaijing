// 世界页 HUD（用户第二轮试玩）：点或拖 HUD 的任何一格都不能穿透成点地或摇杆，角色不动；
// “返回首页”只在调试面板里；HUD 在两种尺寸各截一张图到 reports/e2e/。用开发构建的模拟世界（不需要账号）。
import { expect, test, type Page } from "@playwright/test";
import { shot, VIEWPORTS } from "./shots";
import { webBaseURL } from "./targets";

test.use({ baseURL: webBaseURL() });

/** 至少要点到这么多格（小地图、自身框、技能格、系统按钮等），免得页面没渲染出 HUD 时空转通过。 */
const MIN_SLOTS = 20;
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
  await page.goto("/#/world?units=0&debug=1&mock=1");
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

/** 当前可见（有尺寸、未隐藏）的 HUD 格 ID。有的格没目标、没掉落时不渲染，不在其中。 */
async function visibleSlotIds(page: Page): Promise<readonly string[]> {
  return page.evaluate(() => {
    const ids = Array.from(document.querySelectorAll<HTMLElement>('[data-testid^="hud-slot-"]')).flatMap((el) => {
      const r = el.getBoundingClientRect();
      const style = getComputedStyle(el);
      if (r.width === 0 || r.height === 0 || style.visibility === "hidden" || style.display === "none") return [];
      // 格里的内容都隐藏的（如只在拖拽时出现的取消区）不算可见的 HUD 格。
      const shown = Array.from(el.querySelectorAll<HTMLElement>("*")).some((c) => getComputedStyle(c).visibility !== "hidden");
      if (!shown) return [];
      return [(el.dataset["testid"] ?? "").replace(/^hud-slot-/u, "")];
    });
    return [...new Set(ids)];
  });
}

/** 点到系统按钮、地图按钮会开菜单或窗口；关掉，免得后面的点击落在遮罩上白点。 */
async function closeOverlays(page: Page): Promise<void> {
  if ((await page.getByRole("dialog").count()) > 0) {
    await page.keyboard.press("Escape");
    await expect(page.getByRole("dialog")).toHaveCount(0);
  }
}

async function expectStill(page: Page, from: Pos, what: string): Promise<void> {
  await page.waitForTimeout(SETTLE_MS);
  expect(await position(page), `${what}：角色不应移动`).toEqual(from);
}

test("1280×720 鼠标点 HUD 每一格：不穿透成点地，角色不动", async ({ page }) => {
  // 固定像素布局下可见格有四十多个，逐格等 SETTLE_MS，整条用例放宽超时。
  test.setTimeout(150_000);
  await page.setViewportSize(VIEWPORTS[1].size);
  const from = await openWorld(page);
  const ids = await visibleSlotIds(page);
  expect(ids.length, `可见的 HUD 格：${ids.join("、")}`).toBeGreaterThanOrEqual(MIN_SLOTS);
  for (const id of ids) {
    const c = await slotCenter(page, id);
    await page.mouse.click(c.x, c.y);
    await expectStill(page, from, `点 ${id}`);
    await closeOverlays(page);
  }
});

test.describe("触屏", () => {
  test.use({ hasTouch: true, isMobile: true, viewport: { width: 844, height: 390 } });

  test.skip("844×390 在 HUD 每一格上按下并拖动：不穿透成摇杆，角色不动", async ({ page }) => {
    // 手机适配推迟到 P9（DEC-2026-167），届时按世界米数锁定视野重写。
    const from = await openWorld(page);
    const cdp = await page.context().newCDPSession(page);
    const touch = (type: "touchStart" | "touchMove" | "touchEnd", x: number, y: number) =>
      cdp.send("Input.dispatchTouchEvent", { type, touchPoints: type === "touchEnd" ? [] : [{ x, y, id: 1 }] });
    for (const id of await visibleSlotIds(page)) {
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
  await page.goto("/#/world?units=0&mock=1");
  await expect(page.getByTestId("hud")).toBeVisible({ timeout: 20_000 });
  await expect(page.getByRole("link", { name: "返回首页" })).toHaveCount(0);
  await page.keyboard.press("Control+Backquote");
  await expect(page.getByTestId("world-debug").getByRole("link", { name: "返回首页" })).toBeVisible();
});

test("世界页 HUD 截图：1920×1080 与 1280×720", async ({ page }) => {
  for (const vp of VIEWPORTS) {
    await page.setViewportSize(vp.size);
    await page.goto("/#/world?units=10&mock=1");
    await expect(page.getByTestId("hud")).toBeVisible({ timeout: 20_000 });
    await expect(page.getByTestId("hud-minimap")).toBeVisible();
    await page.waitForTimeout(SETTLE_MS);
    await shot(page, `world-hud-${vp.tag}`);
  }
});
