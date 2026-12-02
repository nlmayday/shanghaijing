// 登录页适配与输入框稳定（用户试玩反馈 2026-12-02）：
// 1) 任何窗口高度下登录面板整块在视口内、离底边不少于 48 像素，标志与面板不重叠；
// 2) 输入、清空、出错、聚焦、失焦时，面板与每个输入框的位置、尺寸都不变（登录、注册、建角取名三处）。
// 量布局只能用真浏览器（jsdom 不算布局）；对本地 vite 开发预览页跑：SHJ_WEB_URL=http://localhost:<端口>。
import { expect, test, type Page } from "@playwright/test";
import { webBaseURL } from "./targets";

test.use({ baseURL: webBaseURL() });

const MIN_BOTTOM_GAP = 48;
const TOLERANCE = 0.5;

interface Box {
  readonly left: number;
  readonly top: number;
  readonly width: number;
  readonly height: number;
}

async function box(page: Page, selector: string): Promise<Box> {
  return page
    .locator(selector)
    .first()
    .evaluate((el) => {
      const r = el.getBoundingClientRect();
      return { left: r.left, top: r.top, width: r.width, height: r.height };
    });
}

const SIZES = [
  { width: 1280, height: 720 },
  { width: 1280, height: 800 },
  { width: 1920, height: 964 },
  { width: 1920, height: 1080 },
  { width: 2000, height: 964 },
  { width: 2000, height: 1080 },
] as const;

for (const size of SIZES) {
  test(`登录页 ${size.width}×${size.height}：面板离底边≥48、整块在视口内，标志与面板不重叠`, async ({ page }) => {
    await page.setViewportSize(size);
    await page.goto("/#/dev/screens?s=login");
    await expect(page.locator(".acct-card")).toBeVisible({ timeout: 20_000 });
    await page.waitForTimeout(300);
    const card = await box(page, ".acct-card");
    const brand = await box(page, ".acct-title");
    expect(card.top, "面板上边").toBeGreaterThanOrEqual(0);
    expect(card.left, "面板左边").toBeGreaterThanOrEqual(0);
    expect(size.height - (card.top + card.height), `面板离底边（面板 ${JSON.stringify(card)}）`).toBeGreaterThanOrEqual(MIN_BOTTOM_GAP);
    expect(brand.top, "标志上边").toBeGreaterThanOrEqual(0);
    expect(brand.top + brand.height, "标志下边应在面板上边之上").toBeLessThanOrEqual(card.top);
  });
}

test("登录页 1920×1080：标志宽约 640，面板与标志作为一组竖直居中", async ({ page }) => {
  await page.setViewportSize({ width: 1920, height: 1080 });
  await page.goto("/#/dev/screens?s=login");
  await expect(page.locator(".acct-card")).toBeVisible({ timeout: 20_000 });
  await page.waitForTimeout(300);
  const brand = await box(page, ".acct-title");
  const card = await box(page, ".acct-card");
  expect(brand.width, "标志宽").toBeGreaterThanOrEqual(600);
  expect(brand.width, "标志宽").toBeLessThanOrEqual(680);
  const above = brand.top;
  const below = 1080 - (card.top + card.height);
  expect(Math.abs(above - below), `上空 ${above} 与下空 ${below}`).toBeLessThanOrEqual(1080 * 0.12);
});

test("登录页刚打开不显示校验提示", async ({ page }) => {
  await page.setViewportSize({ width: 1920, height: 1080 });
  await page.goto("/#/dev/screens?s=login");
  await expect(page.locator(".acct-card")).toBeVisible({ timeout: 20_000 });
  await expect(page.locator('.ui-textfield[data-view="error"]')).toHaveCount(0);
  await expect(page.locator(".ui-textfield__note--error")).toHaveCount(0);
});

interface Snap {
  readonly [selector: string]: readonly Box[];
}

const WATCHED = [".acct-card, .create-form", ".ui-textfield", ".ui-textfield__input", ".ui-button--hero"] as const;

async function snapshot(page: Page): Promise<Snap> {
  return page.evaluate((selectors) => {
    const out: Record<string, { left: number; top: number; width: number; height: number }[]> = {};
    for (const s of selectors) {
      out[s] = Array.from(document.querySelectorAll(s)).map((el) => {
        const r = el.getBoundingClientRect();
        return { left: r.left, top: r.top, width: r.width, height: r.height };
      });
    }
    return out;
  }, WATCHED);
}

function expectSame(before: Snap, after: Snap, step: string): void {
  for (const sel of WATCHED) {
    const a = before[sel] ?? [];
    const b = after[sel] ?? [];
    expect(b.length, `${step}：${sel} 个数`).toBe(a.length);
    a.forEach((x, i) => {
      const y = b[i] as Box;
      for (const k of ["left", "top", "width", "height"] as const) {
        expect(Math.abs(y[k] - x[k]), `${step}：${sel}[${i}].${k} 由 ${x[k]} 变为 ${y[k]}`).toBeLessThanOrEqual(TOLERANCE);
      }
    });
  }
}

const SCREENS = [
  { name: "登录", hash: "login", inputs: ".acct-form .ui-textfield__input", submit: ".ui-button--hero" },
  { name: "注册", hash: "register", inputs: ".acct-form .ui-textfield__input", submit: ".ui-button--hero" },
  { name: "建角取名", hash: "create", inputs: ".create-form .ui-textfield__input", submit: null },
] as const;

for (const screen of SCREENS) {
  test(`${screen.name}：输入、清空、出错、聚焦、失焦时面板与输入框位置尺寸不变`, async ({ page }) => {
    await page.setViewportSize({ width: 1920, height: 1080 });
    await page.goto(`/#/dev/screens?s=${screen.hash}`);
    const inputs = page.locator(screen.inputs);
    await expect(inputs.first()).toBeVisible({ timeout: 20_000 });
    await page.waitForTimeout(500);
    const first = inputs.first();
    await first.fill("");
    await first.blur();
    await page.waitForTimeout(250);
    const base = await snapshot(page);
    const check = async (step: string): Promise<void> => {
      await page.waitForTimeout(250);
      expectSame(base, await snapshot(page), step);
    };
    await first.focus();
    await check("聚焦");
    await first.pressSequentially("a");
    await check("输入一个字");
    await first.pressSequentially("bcdefghij");
    await check("输入多个字");
    await first.fill("");
    await check("清空");
    await first.blur();
    await check("失焦（空，出错）");
    const count = await inputs.count();
    for (let i = 1; i < count; i += 1) {
      const other = inputs.nth(i);
      await other.focus();
      await other.pressSequentially("x");
      await check(`第 ${i + 1} 个框输入`);
      await other.fill("");
      await other.blur();
      await check(`第 ${i + 1} 个框清空失焦`);
    }
    if (screen.submit !== null) {
      await page.locator(screen.submit).first().click({ force: true });
      await check("点提交");
    }
  });
}
