// P1-C19 PC 界面交互验收截图：真服世界里技能栏悬停提示；HUD 上可拖动的窗口式面板（P1 还没有游戏内面板，
// 用开发预览页 #/dev/screens?s=hud&win=1）。1920×1080 与 1280×720 各一张，写到 reports/e2e/（不进 git）。
import { expect, test } from "@playwright/test";
import { shot, VIEWPORTS } from "./shots";
import { webBaseURL } from "./targets";
import { ensureCharacter, enterWorld } from "./world-entry";

test.use({ baseURL: webBaseURL() });

const ROLE = "train";
const DRAG = { dx: 320, dy: 140 } as const;

test("真服 HUD：悬停 1 号技能格出现提示（技能名、快捷键），两种尺寸截图", async ({ page, request }) => {
  await ensureCharacter(request, ROLE);
  await page.setViewportSize(VIEWPORTS[0].size);
  await enterWorld(page, request, ROLE, { openDebug: false });
  for (const vp of VIEWPORTS) {
    await page.setViewportSize(vp.size);
    await page.mouse.move(0, 0);
    const key = page.getByTestId("hud-slot-skill-1").locator("button").first();
    await key.hover();
    const tip = page.getByRole("tooltip");
    await expect(tip).toBeVisible();
    await expect(tip.getByTestId("skill-tip-key")).toHaveText("1");
    const box = await tip.boundingBox();
    const size = page.viewportSize() ?? vp.size;
    if (!box) throw new Error("提示框没有位置");
    expect(box.x, "提示框不出左边").toBeGreaterThanOrEqual(0);
    expect(box.x + box.width, "提示框不出右边").toBeLessThanOrEqual(size.width);
    expect(box.y, "提示框不出上边").toBeGreaterThanOrEqual(0);
    await shot(page, `hud-tooltip-${vp.tag}`);
  }
});

test("窗口式面板：按住标题栏拖动后位置改变、仍在视口内，两种尺寸截图", async ({ page }) => {
  for (const vp of VIEWPORTS) {
    await page.setViewportSize(vp.size);
    await page.goto("/#/dev/screens?s=hud&win=1");
    await page.reload();
    const win = page.getByRole("dialog");
    await expect(win).toBeVisible();
    const header = win.locator(".ui-panel__header");
    const before = await header.boundingBox();
    if (!before) throw new Error("没有标题栏");
    await page.mouse.move(before.x + 40, before.y + before.height / 2);
    await page.mouse.down();
    await page.mouse.move(before.x + 40 + DRAG.dx, before.y + before.height / 2 + DRAG.dy, { steps: 8 });
    await page.mouse.up();
    const after = await header.boundingBox();
    if (!after) throw new Error("拖动后没有标题栏");
    expect(after.x - before.x).toBeCloseTo(DRAG.dx, -1);
    expect(after.y - before.y).toBeCloseTo(DRAG.dy, -1);
    const size = page.viewportSize() ?? vp.size;
    expect(after.y + after.height, "标题栏仍在视口内").toBeLessThanOrEqual(size.height);
    await page.waitForTimeout(600);
    await shot(page, `hud-window-${vp.tag}`);
  }
});
