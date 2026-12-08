// 登录页适配与输入框稳定（用户试玩反馈 2026-12-02）：
// 1) 任何窗口高度下登录面板整块在视口内、离底边不少于 48 像素，标志与面板不重叠；
// 2) 输入、清空、出错、聚焦、失焦时，面板与每个输入框的位置、尺寸都不变（登录、注册、建角取名三处）。
// 量布局只能用真浏览器（jsdom 不算布局）；对本地 vite 开发预览页跑：SHJ_WEB_URL=http://localhost:<端口>。
import { expect, test, type Page } from "@playwright/test";
import { webBaseURL } from "./targets";

test.use({ baseURL: webBaseURL() });

// 量的是落定后的布局（2026-12-08 开发机上量到中途）：关掉入场淡入上浮与氛围动效（61cd5116），
// 再等标志图、字体与缩放（ResizeObserver 下一帧才生效）都落定，面板位置连续两次读数不变才量。
test.beforeEach(async ({ page }) => {
  await page.emulateMedia({ reducedMotion: "reduce" });
});

/** 等页面落定：.acct-card 的位置尺寸隔 200 毫秒连续两次相同（最多等 5 秒）。 */
async function settled(page: Page): Promise<void> {
  let last = "";
  for (let i = 0; i < 25; i += 1) {
    const now = JSON.stringify(await box(page, ".acct-card"));
    if (now === last) return;
    last = now;
    await page.waitForTimeout(200);
  }
}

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
    await settled(page);
    const card = await box(page, ".acct-card");
    const brand = await box(page, ".acct-brand__logo");
    expect(card.top, "面板上边").toBeGreaterThanOrEqual(0);
    expect(card.left, "面板左边").toBeGreaterThanOrEqual(0);
    expect(size.height - (card.top + card.height), `面板离底边（面板 ${JSON.stringify(card)}）`).toBeGreaterThanOrEqual(MIN_BOTTOM_GAP - TOLERANCE);
    expect(brand.top, "标志上边").toBeGreaterThanOrEqual(0);
    expect(brand.top + brand.height, "标志下边应在面板上边之上").toBeLessThanOrEqual(card.top);
  });
}

test("登录页 1920×1080：标志宽约 640，面板与标志作为一组竖直居中", async ({ page }) => {
  await page.setViewportSize({ width: 1920, height: 1080 });
  await page.goto("/#/dev/screens?s=login");
  await expect(page.locator(".acct-card")).toBeVisible({ timeout: 20_000 });
  await settled(page);
  const brand = await box(page, ".acct-brand__logo");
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

// 总指挥 2026-12-02（用户在开发机上又看到“有字和没字时输入框会变”）：同一个输入框空着与有字两种状态完全同尺寸——
// 占位符与输入文字同字号、同行高；密码框有字切成圆点后行高不变；浏览器自动填充（:-webkit-autofill）不改背景、字体与内边距。
const INPUTS = ["账号名", "密码"] as const;

async function inputBox(page: Page, label: string): Promise<Box> {
  const r = await page.getByLabel(label, { exact: true }).boundingBox();
  if (r === null) throw new Error(`找不到输入框 ${label}`);
  return { left: r.x, top: r.y, width: r.width, height: r.height };
}

// 密码框有字时显示成圆点（另一种字形），框高也不能变——“密码”这一条覆盖。
for (const label of INPUTS) {
  test(`登录页“${label}”：空着与有字两种状态，输入框位置尺寸完全相同`, async ({ page }) => {
    await page.setViewportSize({ width: 1920, height: 1080 });
    await page.goto("/#/dev/screens?s=login");
    const field = page.getByLabel(label, { exact: true });
    await expect(field).toBeVisible();
    await settled(page);
    const empty = await inputBox(page, label);
    await field.fill("测试字样abc123");
    expect(await inputBox(page, label)).toEqual(empty);
    await field.fill("");
    expect(await inputBox(page, label)).toEqual(empty);
  });
}

test("登录页：输入框的占位符与输入文字同字号同行高，自动填充时背景、字体、内边距不变", async ({ page }) => {
  await page.setViewportSize({ width: 1920, height: 1080 });
  await page.goto("/#/dev/screens?s=login");
  const field = page.getByLabel("账号名", { exact: true });
  await expect(field).toBeVisible();
  const styles = await field.evaluate((el) => {
    const pick = (s: CSSStyleDeclaration) => ({ size: s.fontSize, weight: s.fontWeight, line: s.lineHeight, family: s.fontFamily, pad: s.padding, bg: s.backgroundColor, height: s.height });
    const plain = pick(getComputedStyle(el));
    const holder = pick(getComputedStyle(el, "::placeholder"));
    return { plain, holder };
  });
  expect(styles.holder.size, "占位符字号").toBe(styles.plain.size);
  // Chrome 对 ::placeholder 的行高总报 normal（内部固定，CSS 改不动），所以不比行高；
  // 框高由输入框自身的固定 height（border-box）决定，占位符改不动框高。
  expect(styles.plain.line, "输入框要有固定行高，不能是 normal").not.toBe("normal");
  const fixedHeight = await field.evaluate((el) => el.style.height === "" && getComputedStyle(el).boxSizing === "border-box");
  expect(fixedHeight, "输入框用 border-box 固定高度").toBe(true);
  // Chrome 自动填充：样式表里要有 :-webkit-autofill 规则把背景、字体、内边距锁成普通状态（无法在无头浏览器里真的触发自动填充，查规则是否存在且生效项齐全）。
  const autofill = await page.evaluate(() => {
    const rules: string[] = [];
    for (const sheet of Array.from(document.styleSheets)) {
      let list: CSSRuleList;
      try {
        list = sheet.cssRules;
      } catch {
        continue;
      }
      for (const r of Array.from(list)) if (r instanceof CSSStyleRule && r.selectorText.includes(":-webkit-autofill") && r.selectorText.includes("ui-textfield__input")) rules.push(r.cssText);
    }
    return rules.join("\n");
  });
  expect(autofill, "要有 .ui-textfield__input:-webkit-autofill 规则").not.toBe("");
  for (const prop of ["-webkit-text-fill-color", "box-shadow", "font", "padding"]) expect(autofill, `自动填充规则要锁住 ${prop}`).toContain(prop);
});
