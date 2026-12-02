// 选角与建角（UI-ROLE-001/002，试玩反馈与 DEC-2026-144）：建角页常驻名称规则与名称错误文案、
// 重用请求号的明确错误、选角页四张卡在两种尺寸下都不溢出；截图写到仓库根目录的 reports/e2e/（不进 git）。
// 账号见 accounts.ts：“create”账号最多一个角色（总留有空槽进创建页）；选角页布局用接口桩给出最长内容。
import { expect, test, type APIRequestContext, type Page } from "@playwright/test";
import { ACCOUNT_API, account, apiToken, call, randomHanName, reuseProbe, saveReuseProbe } from "./accounts";
import { shot, VIEWPORTS } from "./shots";
import { webBaseURL } from "./targets";

test.use({ baseURL: webBaseURL() });

const PLACEHOLDER_TEXT = "2–8 个汉字";
const RULE_TEXT = "只能用汉字，不能含空格、字母、数字和符号";
const LATIN_DIGIT_TEXT = "角色名只能使用汉字，不能含字母或数字";
const SLOT_COUNT = 4;
const CREATE = "create";

function createBody(requestId: string, name: string): object {
  return { requestId, name, classId: "qmj", appearance: { presetId: "default" } };
}

async function loginUI(page: Page, request: APIRequestContext, role: string): Promise<void> {
  const c = await account(request, role);
  await page.goto("/");
  await page.getByLabel("账号名").fill(c.accountName);
  await page.getByLabel("密码", { exact: true }).fill(c.password);
  await page.getByRole("button", { name: "进入游戏" }).click();
  await expect(page.locator('[data-screen="UI-ROLE-001"]')).toBeVisible();
}

/** 每个元素整块落在视口宽度里（不被截掉），页面也不横向溢出。 */
async function expectWithinWidth(page: Page, selector: string, what: string): Promise<void> {
  const width = page.viewportSize()?.width ?? 0;
  const boxes = await page.locator(selector).evaluateAll((els) => els.map((el) => el.getBoundingClientRect().toJSON() as { left: number; right: number }));
  expect(boxes.length, `${what} 数量`).toBeGreaterThan(0);
  boxes.forEach((b, i) => {
    expect(b.left, `${what}[${i}] 左边`).toBeGreaterThanOrEqual(0);
    expect(b.right, `${what}[${i}] 右边（视口宽 ${width}）`).toBeLessThanOrEqual(width);
  });
  expect(await page.evaluate(() => document.documentElement.scrollWidth), "页面横向宽度").toBeLessThanOrEqual(width);
}

test("建角页 1920×1080 与 1280×720：常驻取名规则，输入 Abc 失焦后显示字母数字错误（截图）", async ({ page, request }) => {
  await page.setViewportSize(VIEWPORTS[0].size);
  await loginUI(page, request, CREATE);
  await page.getByRole("button", { name: "创建角色" }).first().click();
  await expect(page.locator('[data-screen="UI-ROLE-002"]')).toBeVisible();
  const nameInput = page.getByLabel("角色名");
  await expect(nameInput).toHaveAttribute("placeholder", PLACEHOLDER_TEXT);
  await nameInput.fill("Abc");
  await expect(page.getByTestId("name-rule")).toHaveText(RULE_TEXT);
  // 格式错误失焦才显示：输入中不提示，离开名字框后才出现。
  await expect(page.getByRole("alert")).toHaveCount(0);
  await nameInput.blur();
  await expect(page.getByRole("alert")).toHaveText(LATIN_DIGIT_TEXT);
  // 预检只提示不拦截：提交后服务端返回 CHARACTER_NAME_LATIN_DIGIT，显示同一句文案。
  const reply = page.waitForResponse((r) => r.url().endsWith(`${ACCOUNT_API}CreateCharacter`));
  await page.getByRole("button", { name: "创建", exact: true }).click();
  expect(await (await reply).json()).toMatchObject({ code: "ERROR_CODE_CHARACTER_NAME_LATIN_DIGIT" });
  for (const vp of VIEWPORTS) {
    await page.setViewportSize(vp.size);
    await expect(page.getByTestId("name-rule")).toHaveText(RULE_TEXT);
    await expect(page.getByRole("alert")).toHaveText(LATIN_DIGIT_TEXT);
    await shot(page, `create-character-${vp.tag}`);
  }
});

test("同一 request_id 换名字再建角：REQUEST_ID_REUSED（409）；内容相同的重复返回原角色（DEC-2026-144②）", async ({ request }) => {
  const token = await apiToken(request, CREATE);
  let probe = reuseProbe(CREATE);
  if (probe === undefined) {
    const fresh = { requestId: "e2e-reuse-1", name: randomHanName() };
    const first = await call(request, "CreateCharacter", createBody(fresh.requestId, fresh.name), token);
    expect(first.status, `建角失败：${JSON.stringify(first.json)}`).toBe(200);
    saveReuseProbe(CREATE, fresh);
    probe = fresh;
  }
  const repeat = await call(request, "CreateCharacter", createBody(probe.requestId, probe.name), token);
  expect(repeat.status, `重复提交：${JSON.stringify(repeat.json)}`).toBe(200);
  expect(repeat.json["character"]).toMatchObject({ name: probe.name });
  const reused = await call(request, "CreateCharacter", createBody(probe.requestId, randomHanName()), token);
  expect(reused).toMatchObject({ status: 409, json: { code: "ERROR_CODE_REQUEST_ID_REUSED" } });
  const again = await call(request, "CreateCharacter", createBody(probe.requestId, probe.name), token);
  expect(again.json["character"]).toEqual(repeat.json["character"]);
});

/** 选角页最长的内容：八字名、在线标签、进过世界（有地图与登录时刻）。布局只看界面，账号接口用桩。 */
function longestRoster(): object {
  const characters = Array.from({ length: SLOT_COUNT }, (_, i) => ({
    characterId: String(9_000_000 + i),
    name: "一二三四五六七八",
    classId: "qmj",
    realmNode: 1,
    lastMapId: "w01",
    lastLoginUnixMs: String(Date.UTC(2026, 11, 1, 12, 34)),
    appearance: { presetId: "default" },
    online: i === 0,
  }));
  return { characters, slotCount: SLOT_COUNT, openClassIds: ["qmj"] };
}

async function stubRoster(page: Page): Promise<void> {
  const reply = (body: object) => ({ status: 200, contentType: "application/json", body: JSON.stringify(body) });
  await page.route(`**${ACCOUNT_API}Login`, (route) =>
    route.fulfill(reply({ outcome: "LOGIN_OUTCOME_READY", accountId: "1", sessionToken: "e2e-stub", sessionExpiresAtUnixMs: String(Date.now() + 3_600_000) })),
  );
  await page.route(`**${ACCOUNT_API}ListCharacters`, (route) => route.fulfill(reply(longestRoster())));
}

test("选角页四张角色卡：1920×1080 与 1280×720 下卡片与“退出登录”都在视口内（截图）", async ({ page }) => {
  await stubRoster(page);
  await page.setViewportSize(VIEWPORTS[0].size);
  await page.goto("/");
  await page.getByLabel("账号名").fill("e2e_layout");
  await page.getByLabel("密码", { exact: true }).fill("layout-only");
  await page.getByRole("button", { name: "进入游戏" }).click();
  await expect(page.locator("[data-testid^='role-card-']")).toHaveCount(SLOT_COUNT);
  for (const vp of VIEWPORTS) {
    await page.setViewportSize(vp.size);
    await expectWithinWidth(page, "[data-testid^='role-card-']", "角色卡");
    await expectWithinWidth(page, ".role-screen__logout", "退出登录");
    await shot(page, `roster-${vp.tag}`);
  }
  // 浏览器窗口不一定正好是基准尺寸：两档之间与更大的常见窗口同样不能截掉卡片或按钮。
  // 字号最大档（04_ux/02 §10 的 130%）同样不溢出。
  for (const scale of ["100", "130"]) {
    await page.evaluate((s) => document.documentElement.setAttribute("data-font-scale", s), scale);
    for (const size of SWEEP) {
      await page.setViewportSize(size);
      const tag = `${size.width}×${size.height} 字号 ${scale}%`;
      await expectWithinWidth(page, "[data-testid^='role-card-']", `角色卡 ${tag}`);
      await expectWithinWidth(page, ".role-screen__logout", `退出登录 ${tag}`);
    }
  }
});

const SWEEP = [
  { width: 667, height: 375 },
  { width: 1024, height: 576 },
  { width: 1180, height: 640 },
  { width: 1280, height: 600 },
  { width: 1280, height: 800 },
  { width: 1366, height: 768 },
  { width: 1440, height: 900 },
  { width: 1920, height: 1080 },
] as const;
