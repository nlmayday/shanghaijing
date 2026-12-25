// 客户端冒烟（P0-C12，试玩 G10）：样张页与世界原型页能打开，关键元素存在。
import { expect, test, type Page } from "@playwright/test";
import { webBaseURL } from "./targets";

test.use({ baseURL: webBaseURL() });

const CONTROLS = ["button", "panel", "item-slot", "toast", "confirm", "tabs", "progress"] as const;
const MIN_STATES = 5;

// PC 优先（60c9a88d）：样张页只有 1280×720 与 1920×1080 两档；844×390 留到 P9 手机适配。
const VIEWPORTS = [
  { name: "1280×720", size: { width: 1280, height: 720 }, mode: "pc" },
  { name: "1920×1080", size: { width: 1920, height: 1080 }, mode: "pc-1080" },
] as const;

for (const vp of VIEWPORTS) {
  test(`样张页 ${vp.name}：七个控件区块都在，每块至少五种状态`, async ({ page }) => {
    await page.setViewportSize(vp.size);
    await page.goto("/#/dev/gallery");
    await page.getByRole("button", { name: vp.name, exact: true }).click();
    await expect(page.locator(".gallery__frame")).toHaveAttribute("data-viewport", vp.mode);
    for (const id of CONTROLS) {
      const block = page.locator(`[data-control="${id}"]`);
      await expect(block, `控件区块 ${id}`).toBeVisible();
      expect(await block.locator("[data-sample-state]").count(), `${id} 的状态数`).toBeGreaterThanOrEqual(MIN_STATES);
    }
  });
}

interface Pos {
  readonly x: number;
  readonly y: number;
}

/** 调试层的角色世界坐标（米；x 向东、y 向北，docs/architecture/world-projection.md）。 */
async function position(page: Page): Promise<Pos> {
  const debug = page.getByTestId("world-debug");
  return { x: Number(await debug.getAttribute("data-x")), y: Number(await debug.getAttribute("data-y")) };
}

/** 2:1 等距投影下屏幕向右即 x − y 增大；等它比起点至少大 minGain 米。 */
async function expectMovedScreenRight(page: Page, from: Pos, minGain: number): Promise<void> {
  await expect
    .poll(async () => {
      const p = await position(page);
      return p.x - p.y - (from.x - from.y);
    }, { message: "角色应朝屏幕右方移动（x − y 增大）", timeout: 10_000 })
    .toBeGreaterThan(minGain);
}

async function openWorld(page: Page): Promise<Pos> {
  await page.goto("/#/world?units=10&debug=1&mock=1");
  await expect(page.getByTestId("world-canvas")).toBeVisible();
  const debug = page.getByTestId("world-debug");
  // 世界会话（烘焙地图加载、场景创建）是异步建立的，建好之前调试层停在初值 0.00, 0.00（P1-C08 起）；
  // 此时点击或拖动没有输入绑定，坐标“稳定”也不代表已就绪。等到出现出生点坐标。
  await expect(debug).not.toHaveAttribute("data-x", "0.00", { timeout: 20_000 });
  // 等首帧把角色放到位，坐标稳定后再记起点。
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

const MOVE_GAIN_M = 0.5;
const DRAG_PX = 60;
const HOLD_MS = 1_500;
const CLICK_OFFSET_PX = 160;

test.describe("世界页移动（触屏摇杆）", () => {
  test.use({ hasTouch: true, isMobile: true, viewport: { width: 844, height: 390 } });

  test.skip("844×390：在左侧按下并向右拖动摇杆，角色朝屏幕右方移动", async ({ page }) => {
    // 手机适配推迟到 P9（DEC-2026-167），届时按世界米数锁定视野重写。
    const from = await openWorld(page);
    const box = await page.getByTestId("world-canvas").boundingBox();
    if (!box) throw new Error("没有画布");
    const sx = box.x + box.width * 0.15;
    // 左下是调试面板（P1-C09 起会拦下触摸），摇杆区取其上方的空地。
    const sy = box.y + box.height * 0.4;
    const cdp = await page.context().newCDPSession(page);
    const touch = (type: "touchStart" | "touchMove" | "touchEnd", x: number, y: number) =>
      cdp.send("Input.dispatchTouchEvent", { type, touchPoints: type === "touchEnd" ? [] : [{ x, y, id: 1 }] });
    await touch("touchStart", sx, sy);
    for (let i = 1; i <= 6; i++) await touch("touchMove", sx + (DRAG_PX * i) / 6, sy);
    await page.waitForTimeout(HOLD_MS);
    await expectMovedScreenRight(page, from, MOVE_GAIN_M);
    await touch("touchEnd", sx + DRAG_PX, sy);
  });
});

test("1280×720：鼠标左键点角色右侧的地面，角色朝屏幕右方移动", async ({ page }) => {
  await page.setViewportSize({ width: 1280, height: 720 });
  const from = await openWorld(page);
  const box = await page.getByTestId("world-canvas").boundingBox();
  if (!box) throw new Error("没有画布");
  // 镜头跟随角色，角色在画布中央。
  await page.mouse.click(box.x + box.width / 2 + CLICK_OFFSET_PX, box.y + box.height / 2);
  await expectMovedScreenRight(page, from, MOVE_GAIN_M);
});

test("世界页默认不显示调试面板，Ctrl+反引号可切换", async ({ page }) => {
  await page.setViewportSize({ width: 844, height: 390 });
  await page.goto("/#/world?units=10&mock=1");
  await expect(page.getByTestId("world-canvas")).toBeVisible();
  await expect(page.getByTestId("world-debug")).toHaveCount(0);
  await page.keyboard.press("Control+Backquote");
  await expect(page.getByTestId("world-debug")).toBeVisible();
});

test("世界页 #/world?units=50&debug=1：画布存在，调试层能读到角色位置", async ({ page }) => {
  await page.setViewportSize({ width: 844, height: 390 });
  await page.goto("/#/world?units=50&debug=1&mock=1");
  await expect(page.getByTestId("world-canvas")).toBeVisible();
  await expect(page.getByTestId("world-units")).toHaveValue("50");
  const debug = page.getByTestId("world-debug");
  await expect(debug).toBeVisible();
  const x = Number(await debug.getAttribute("data-x"));
  const y = Number(await debug.getAttribute("data-y"));
  expect(Number.isFinite(x), "角色 x 坐标").toBe(true);
  expect(Number.isFinite(y), "角色 y 坐标").toBe(true);
});

// P1-D12 部署实测：锚点样式缺规则时格子会落到左上角被自身框盖住。PC 优先（P1-C18）后技能栏在底部居中：
// 样张页技能区“正常”状态里，普攻键要可见，整格落在 HUD 画面下半、普攻在中线左侧（1–8 号在它右边）。
for (const vp of VIEWPORTS) {
  // 照 mir3 比例改固定像素后（8b4b861a），技能底座按真实窗口宽度定位、窄时右推让开聊天框，样张格比窗口窄，
  // 所以不再比样张画面的中线；“居中”由 hud-layout.test.ts 按真实窗口量。这里只验普攻在底部、在 1 号键左边。
  test(`样张页 ${vp.name}：技能栏普攻键在底部、在 1 号键左边`, async ({ page }) => {
    await page.setViewportSize(vp.size);
    await page.goto("/#/dev/gallery");
    await page.getByRole("button", { name: vp.name, exact: true }).click();
    const sample = page.locator('[data-control="skill-bar"] [data-sample-state="ready"]');
    const screen = sample.locator(".gallery-screen--hud");
    const slot = sample.getByTestId("hud-slot-skill-basic");
    await expect(slot.locator("[data-testid^='skill-key-']")).toBeVisible();
    const s = await screen.boundingBox();
    const b = await slot.boundingBox();
    if (!s || !b) throw new Error("没有 HUD 画面或普攻格");
    expect(b.x, "普攻格不出左边").toBeGreaterThanOrEqual(s.x - 1);
    const one = await sample.getByTestId("hud-slot-skill-1").boundingBox();
    if (!one) throw new Error("没有 1 号技能格");
    expect(b.x + b.width, "普攻格在 1 号键左边").toBeLessThanOrEqual(one.x + 1);
    expect(b.y, "普攻格上边在画面下半").toBeGreaterThan(s.y + s.height / 2);
    expect(b.y + b.height, "普攻格不出下边").toBeLessThanOrEqual(s.y + s.height + 1);
  });
}

// P2-B18（总指挥 2026-12-26）：注册页协议勾选默认不勾；不勾时即使字段都填好，创建账号也是禁用的。
test("注册页：协议默认不勾，不勾时创建账号禁用；勾选后可提交", async ({ page }) => {
  await page.setViewportSize({ width: 1920, height: 1080 });
  await page.goto("/");
  await page.getByRole("button", { name: "注册新账号" }).click();
  await page.getByLabel("账号名").fill("e2e_agree_probe");
  await page.getByLabel("密码", { exact: true }).fill("probe-pass-123");
  await page.getByLabel("确认密码").fill("probe-pass-123");
  const agree = page.getByRole("checkbox", { name: "我已阅读并同意" });
  const create = page.getByRole("button", { name: /创建账号/u });
  await expect(agree).toHaveAttribute("aria-checked", "false");
  await expect(create).toHaveAttribute("aria-disabled", "true");
  await expect(page.getByText("请先勾选同意用户协议，再创建账号")).toBeVisible();
  // 协议取到后勾选，按钮可用（不点提交，不建号）。
  await expect(page.getByText(/协议版本 \d+/u)).toBeVisible({ timeout: 10_000 });
  await agree.click();
  await expect(agree).toHaveAttribute("aria-checked", "true");
  await expect(create).not.toHaveAttribute("aria-disabled", "true");
});
