// 试玩清单第 1–5 步与第 2 步（P1-C14）：注册、建角、首次进世界，最后用同一个一次性账号触发账号锁定。
// 限流（总指挥裁决①）：每次完整运行只在第 1 步新注册 1 个号；这个号只在本文件里用，第 2 步把它锁 15 分钟，之后不再用。
// 本文件独占一台设备（单独的浏览器上下文 = 单独的设备 ID），认证请求合计不超过 9 次（注册、自动登录、至多 6 次错密码，
// 再加至多 1 次余量），由 auth-budget.ts 保证一分钟内不超过设备限额。
// 顺序：1 → 3 → 4 → 5 → 2。第 2 步放最后，因为锁定后这个号再也登不进去；第 3–5 步用的就是第 1 步注册的号（首次进世界才在出生点）。
import { randomBytes } from "node:crypto";
import { expect, test } from "@playwright/test";
import { ACCOUNT_API, randomHanName, type Credentials } from "../tests/accounts";
import { webBaseURL } from "../tests/targets";
import { playTutorial } from "../tests/tutorial-run";
import { waitAuthBudget } from "./auth-budget";
import { fillLogin, openDebugPanel, openDevice, type Player } from "./players";
import { SPAWN, SPAWN_RADIUS_M } from "./w01";
import { dist, settle } from "./world";

test.use({ baseURL: webBaseURL() });
test.describe.configure({ mode: "serial" });

const INVALID = "账号或密码不正确。";
const LOCKED = "尝试过于频繁，该账号暂时无法登录，请稍后再试。";
const NAME_LENGTH = "角色名只能使用 2–8 个汉字";
const CLASS_IDS = ["qmj", "zyw", "bcd", "wly"] as const;
const OPEN_CLASS = "qmj";
const ENTER_WITHIN_MS = 5_000;
/** 走完五步强制教学的时间（教学狐灵两只、走路与拾取穿戴，开发机实测两三分钟）。 */
const TUTORIAL_BUDGET_MS = 300_000;
/** 出生点半径之外再放 0.5 米（身体半径与坐标取整）。 */
const SPAWN_TOL_M = 0.5;
/** 账号锁定阈值是 15 分钟内失败 5 次；多给一次，看到锁定就停。 */
const MAX_BAD_LOGINS = 6;
const ALERT_SETTLE_MS = 300;

let once: Player;
let creds: Credentials;

test.beforeAll(async ({ browser }) => {
  once = await openDevice(browser, `e2e-p1-once-${randomBytes(4).toString("hex")}`);
  creds = { accountName: `e2e_${randomBytes(5).toString("hex")}`, password: randomBytes(12).toString("base64url") };
});

test.afterAll(async () => {
  await once.context.close();
});

test("第 1 步 甲注册：注册成功后直接进入角色选择页，角色列表为空", async () => {
  const { page } = once;
  await waitAuthBudget(once.device, 2);
  await page.goto("/");
  await page.getByRole("button", { name: "注册新账号" }).click();
  await fillLogin(page, creds);
  await page.getByLabel("确认密码").fill(creds.password);
  await page.getByRole("checkbox", { name: /我已阅读并同意/ }).click();
  const reg = page.waitForResponse((r) => r.url().endsWith(`${ACCOUNT_API}Register`));
  await page.getByRole("button", { name: "创建账号" }).click();
  expect((await reg).status(), "注册请求").toBe(200);
  await expect(page.locator('[data-screen="UI-ROLE-001"]')).toBeVisible();
  await expect(page.locator("[data-testid^='role-card-']")).toHaveCount(0);
  await expect(page.getByRole("button", { name: "创建角色" }).first()).toBeVisible();
});

test("第 3 步 点空角色槽进创建页：四个门派的定位与团队作用；体修、丹修、御兽显示“本阶段未开放”且不可选", async () => {
  const { page } = once;
  await page.getByRole("button", { name: "创建角色" }).first().click();
  await expect(page.locator('[data-screen="UI-ROLE-002"]')).toBeVisible();
  for (const id of CLASS_IDS) {
    const card = page.getByTestId(`class-card-${id}`);
    await expect(card).toContainText("定位");
    await expect(card).toContainText("团队作用");
    const open = id === OPEN_CLASS;
    await expect(card).toHaveAttribute("data-open", String(open));
    if (open) {
      await expect(card).not.toContainText("本阶段未开放");
    } else {
      await expect(card).toContainText("本阶段未开放");
      await expect(card.getByRole("radio")).toHaveAttribute("aria-disabled", "true");
      // aria-disabled 的键 Playwright 视为不可点；强制点一下，确认点了也选不中。
      await card.getByRole("radio").click({ force: true });
      await expect(card.getByRole("radio")).toHaveAttribute("aria-checked", "false");
    }
  }
  await expect(page.getByTestId(`class-card-${OPEN_CLASS}`).getByRole("radio")).toHaveAttribute("aria-checked", "true");
});

test("第 4 步 1 个字的名字被拒（名称长度）；2–8 个字提交成功，回选角页看到角色卡（门派、炼气初期）", async () => {
  const { page } = once;
  await page.getByLabel("角色名").fill("甲");
  const bad = page.waitForResponse((r) => r.url().endsWith(`${ACCOUNT_API}CreateCharacter`));
  await page.getByRole("button", { name: "创建", exact: true }).click();
  expect(await (await bad).json()).toMatchObject({ code: "ERROR_CODE_CHARACTER_NAME_LENGTH" });
  await expect(page.getByRole("alert").filter({ hasText: NAME_LENGTH })).toBeVisible();
  const name = randomHanName().slice(0, 4);
  await page.getByLabel("角色名").fill(name);
  const good = page.waitForResponse((r) => r.url().endsWith(`${ACCOUNT_API}CreateCharacter`));
  await page.getByRole("button", { name: "创建", exact: true }).click();
  expect((await good).status(), "建角请求").toBe(200);
  await expect(page.locator('[data-screen="UI-ROLE-001"]')).toBeVisible();
  const card = page.locator("[data-testid^='role-card-']");
  await expect(card).toHaveCount(1);
  await expect(card).toContainText(name);
  await expect(card).toContainText("炼气初期");
  // 选角页改为“右侧列表 + 信息卡”：门派写在所选角色的信息卡里，列表行只有头像、名字与境界。
  await expect(page.getByTestId("role-info")).toContainText("青冥剑宗");
});

test("第 5 步 进入世界：5 秒内出现白盒地图，站在青丘驿出生点，先出强制教学第一步；走完教学后左上生命、灵力、境界，底部技能栏（Space 与 1–8，未解锁带锁），右上小地图与连接状态", async () => {
  const { page } = once;
  const started = Date.now();
  await page.getByRole("button", { name: "进入游戏" }).first().click();
  await expect(page.getByTestId("hud-self").getByRole("progressbar", { name: "生命" })).toBeVisible({ timeout: ENTER_WITHIN_MS });
  expect(Date.now() - started, "点“进入游戏”到 HUD 出现（毫秒）").toBeLessThanOrEqual(ENTER_WITHIN_MS);
  await expect(page.getByTestId("world-canvas").locator("canvas")).toBeVisible();
  await openDebugPanel(page);
  const at = await settle(page);
  expect(dist(at, SPAWN), `出生位置 ${at.x}, ${at.y}`).toBeLessThanOrEqual(SPAWN_RADIUS_M + SPAWN_TOL_M);

  // 新角色进世界先走强制教学（P2-C09，P2-C16 按新流程更新）：第一步“移动”有提示条与地面标记，HUD 只放出一部分；
  // 走完五步后才是下面检查的完整 HUD。
  await expect(page.getByTestId("tutorial-hint")).toBeVisible();
  expect((await page.evaluate(() => window.__shjDebug?.tutorial?.() ?? null))?.stepId).toBe("tut_forced_move");
  test.setTimeout(test.info().timeout + TUTORIAL_BUDGET_MS);
  await playTutorial(page);

  const view = page.viewportSize() ?? { width: 0, height: 0 };
  const box = async (id: string) => {
    const b = await page.getByTestId(`hud-slot-${id}`).boundingBox();
    if (b === null) throw new Error(`HUD 格 ${id} 不可见`);
    return b;
  };
  const self = page.getByTestId("hud-self");
  await expect(self.getByRole("progressbar", { name: "灵力" })).toBeVisible();
  await expect(self).toContainText("炼气初期");
  const selfBox = await box("self");
  expect(selfBox.x + selfBox.width, "自身状态在左上").toBeLessThan(view.width / 2);
  expect(selfBox.y + selfBox.height, "自身状态在左上").toBeLessThan(view.height / 2);

  await expect(page.getByTestId("hud-slot-skill-basic")).toContainText("Space");
  for (let i = 1; i <= 8; i++) {
    const slot = page.getByTestId(`hud-slot-skill-${i}`);
    await expect(slot).toContainText(String(i));
    const empty = slot.getByTestId(`skill-slot-empty-s${i}`);
    if ((await empty.count()) > 0) await expect(empty).toHaveAttribute("data-state", "locked");
  }
  const basic = await box("skill-basic");
  expect(basic.y, "技能栏在底部").toBeGreaterThan(view.height / 2);
  const bar1 = await box("skill-1");
  const bar8 = await box("skill-8");
  const barMid = (bar1.x + bar8.x + bar8.width) / 2;
  expect(Math.abs(barMid - view.width / 2), "技能栏 1–8 水平居中").toBeLessThan(view.width * 0.1);

  await expect(page.getByTestId("hud-minimap")).toBeVisible();
  await expect(page.getByTestId("hud-net")).toHaveAttribute("data-level", /ok|weak/);
  for (const id of ["minimap", "net"]) {
    const b = await box(id);
    expect(b.x, `${id} 在右上`).toBeGreaterThan(view.width / 2);
    expect(b.y + b.height, `${id} 在右上`).toBeLessThan(view.height / 2);
  }
});

test("第 2 步 退出后连续输错密码：前几次“账号或密码不正确”，超限后“尝试过于频繁”，两种提示不同", async () => {
  test.setTimeout(180_000);
  // 退出：关掉世界页，在同一台设备上重新打开登录页（会话只在页面内存里）。
  await once.page.close();
  const page = await once.context.newPage();
  await page.goto("/");
  const logout = page.getByRole("button", { name: "退出登录" });
  if (await logout.isVisible()) await logout.click();
  await expect(page.locator('[data-screen="UI-ACC-002"]')).toBeVisible();
  const seen: string[] = [];
  for (let i = 0; i < MAX_BAD_LOGINS && !seen.includes(LOCKED); i++) {
    await waitAuthBudget(once.device, 1);
    await fillLogin(page, { accountName: creds.accountName, password: `${creds.password}-wrong` });
    const reply = page.waitForResponse((r) => r.url().endsWith(`${ACCOUNT_API}Login`));
    await page.getByRole("button", { name: "进入游戏" }).click();
    await reply;
    const alert = page.locator(".acct-error[role='alert']");
    await expect(alert).toBeVisible();
    // 同一提示连续出现时文字不变，等界面按这次回复重新渲染后再读。
    await page.waitForTimeout(ALERT_SETTLE_MS);
    seen.push(((await alert.textContent()) ?? "").trim());
  }
  expect(seen[0], `第一次错密码的提示；依次看到：${seen.join(" | ")}`).toBe(INVALID);
  expect(seen, "超限后看到锁定提示").toContain(LOCKED);
  expect(seen.filter((s) => s !== INVALID && s !== LOCKED), "只出现这两种提示").toEqual([]);
  expect(INVALID).not.toBe(LOCKED);
});
