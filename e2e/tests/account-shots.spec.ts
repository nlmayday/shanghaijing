// 登录、注册的界面打磨验收（P1 界面打磨）：两种基准尺寸下整张表单卡与提交按钮都在视口内（不被截掉、不需滚动），
// 主视觉背景在；另把开发预览页（#/dev/screens，devhost 构建才有）的五个界面各截一张，作为示例数据下的对照。
// 截图写到仓库根目录的 reports/e2e/（不进 git）。
import { expect, test, type Page } from "@playwright/test";
import { shot, VIEWPORTS } from "./shots";
import { webBaseURL } from "./targets";

test.use({ baseURL: webBaseURL() });

// 量的是落定后的布局：关掉入场与氛围动效（61cd5116）；改窗口尺寸后缩放由 ResizeObserver 下一帧才生效，
// 所以换尺寸后等表单卡位置连续两次读数不变再量（2026-12-08 开发机上量到了缩放前的位置）。
test.beforeEach(async ({ page }) => {
  await page.emulateMedia({ reducedMotion: "reduce" });
});

async function settledCard(page: Page): Promise<void> {
  let last = "";
  for (let i = 0; i < 25; i += 1) {
    const now = JSON.stringify(await page.locator(".acct-card").first().boundingBox());
    if (now === last) return;
    last = now;
    await page.waitForTimeout(200);
  }
}

/** 元素整块落在视口里：上下左右都不出界。 */
async function expectInsideViewport(page: Page, selector: string, what: string): Promise<void> {
  const vp = page.viewportSize() ?? { width: 0, height: 0 };
  const box = await page.locator(selector).first().evaluate((el) => el.getBoundingClientRect().toJSON() as DOMRect);
  expect(box.left, `${what} 左边`).toBeGreaterThanOrEqual(0);
  expect(box.top, `${what} 上边`).toBeGreaterThanOrEqual(0);
  expect(box.right, `${what} 右边（视口宽 ${vp.width}）`).toBeLessThanOrEqual(vp.width);
  expect(box.bottom, `${what} 下边（视口高 ${vp.height}）`).toBeLessThanOrEqual(vp.height);
}

test("登录与注册 1920×1080 与 1280×720：表单卡整块在视口内，有主视觉背景（截图）", async ({ page }) => {
  await page.setViewportSize(VIEWPORTS[0].size);
  await page.goto("/");
  await expect(page.locator('[data-screen="UI-ACC-002"]')).toBeVisible({ timeout: 20_000 });
  await expect(page.locator('.keyart[data-variant="full"]')).toBeAttached();
  for (const mode of ["login", "register"] as const) {
    if (mode === "register") await page.getByRole("button", { name: "注册新账号" }).click();
    for (const vp of VIEWPORTS) {
      await page.setViewportSize(vp.size);
      await settledCard(page);
      await expectInsideViewport(page, ".acct-card", `${mode} 表单卡 ${vp.tag}`);
      await expectInsideViewport(page, ".acct-form .ui-button", `${mode} 提交按钮 ${vp.tag}`);
      await shot(page, `${mode}-${vp.tag}`);
    }
  }
});

const PREVIEWS = ["login", "register", "roster", "create", "hud"] as const;

test("开发预览页：五个界面在两种尺寸下各一张（示例数据，对照用）", async ({ page }) => {
  for (const vp of VIEWPORTS) {
    await page.setViewportSize(vp.size);
    for (const s of PREVIEWS) {
      await page.goto(`/#/dev/screens?s=${s}`);
      await page.reload();
      await expect(page.getByTestId("screen-preview")).toBeVisible();
      if (s === "roster") {
        // 四个槽全部可见、不滚动，每行可点区域不小于 44 像素（总指挥验收意见）。
        const m = await page.evaluate(() => {
          const list = document.querySelector(".role-list");
          const rows = Array.from(document.querySelectorAll(".role-row")).map((r) => r.getBoundingClientRect());
          return { scrollable: (list?.scrollHeight ?? 0) > (list?.clientHeight ?? 0), count: rows.length, minHeight: Math.min(...rows.map((r) => r.height)), maxBottom: Math.max(...rows.map((r) => r.bottom)), vh: innerHeight };
        });
        expect(m.count, `选角槽数 ${vp.tag}`).toBe(4);
        expect(m.scrollable, `选角列表不滚动 ${vp.tag}`).toBe(false);
        expect(m.minHeight, `选角行高 ${vp.tag}`).toBeGreaterThanOrEqual(44);
        expect(m.maxBottom, `选角列表在视口内 ${vp.tag}`).toBeLessThanOrEqual(m.vh);
      }
      if (s === "hud") {
        // P1 节点 1 只解锁两个门派技能：第三个门派位显示锁定空槽。
        await expect(page.getByTestId("skill-slot-empty-s3")).toBeVisible();
      }
      // 等立绘、徽记淡入。
      await page.waitForTimeout(800);
      await shot(page, `preview-${s}-${vp.tag}`);
    }
  }
});

/** 用户的高分屏窗口：宽 1000–2000 CSS 像素、高约 646，四张卡排一行时第 4 张与“退出登录”曾被截掉。 */
const WIDE = [1000, 1200, 1440, 1600, 1800, 2000].map((width) => ({ width, height: 646 }));

/** 每个元素整块落在视口宽度里，页面不横向溢出。 */
async function expectWithinWidth(page: Page, selector: string, what: string): Promise<void> {
  const width = page.viewportSize()?.width ?? 0;
  const boxes = await page.locator(selector).evaluateAll((els) => els.map((el) => el.getBoundingClientRect().toJSON() as DOMRect));
  expect(boxes.length, `${what} 数量`).toBeGreaterThan(0);
  boxes.forEach((b, i) => {
    expect(b.left, `${what}[${i}] 左边`).toBeGreaterThanOrEqual(0);
    expect(b.right, `${what}[${i}] 右边（视口宽 ${width}）`).toBeLessThanOrEqual(width);
  });
  expect(await page.evaluate(() => document.documentElement.scrollWidth), "页面横向宽度").toBeLessThanOrEqual(width);
}

test("选角页宽窗口 1000–2000×646：四个槽与“退出登录”都不被截掉（预览页，附 2000×646 截图）", async ({ page }) => {
  await page.setViewportSize(WIDE[0] as { width: number; height: number });
  await page.goto("/#/dev/screens?s=roster");
  await expect(page.locator("[data-testid^='role-card-']")).toHaveCount(2);
  for (const size of WIDE) {
    await page.setViewportSize(size);
    await expectWithinWidth(page, "[data-testid^='role-card-'], .role-row--empty", `角色槽 ${size.width}`);
    await expectWithinWidth(page, ".role-screen__logout", `退出登录 ${size.width}`);
  }
  await page.waitForTimeout(800);
  await shot(page, "preview-roster-2000x646");
});
