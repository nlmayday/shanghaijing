// P2-C10/C11 世界接线：游戏页里按 M 开关地图、点小地图打开地图；右下系统按钮“设置”打开系统菜单、再点菜单里的“设置”进设置窗口，切“镜头远近”后画框立即变化。
// 画框读世界页根元素的 data-camera-preset、data-frame-width（换档即更新，比截图对比稳定）。
// 1920×1080 与 1280×720 各截一组图，写到 reports/e2e/（不进 git）。收尾回到营地安全区，不停在野外。
import { expect, test, type Page } from "@playwright/test";
import { CAMP, CAMP_RADIUS_M } from "../p1/w01";
import { dist, position, walkTo } from "../p1/world";
import { shot, VIEWPORTS } from "./shots";
import { LOCAL_DIST_LAUNCH_ARGS, localDistDir, serveLocalDist } from "./local-dist";
import { webBaseURL } from "./targets";
import { enterFreshWorld, FRESH_HUD_ROLE } from "./tutorial-run";

test.use({ baseURL: webBaseURL(), ...(localDistDir() === null ? {} : { launchOptions: { args: [...LOCAL_DIST_LAUNCH_ARGS] } }) });
// 还没部署的前端改动用本机构建（SHJ_LOCAL_DIST），新号走教学要读带 tutorial() 的调试对象。
test.beforeEach(async ({ context }) => serveLocalDist(context));

// 每次运行新注册、走完教学的号（总指挥 2026-12-26）：共用号“wire”停在教学第 1 步（没有目标框、小地图），又站在怪堆旁会被打死。
const ROLE = FRESH_HUD_ROLE;
/** 收尾时站进营地安全区：离圆心不超过这么远（米），留出余量。 */
const CAMP_SAFE_M = CAMP_RADIUS_M - 6;

const mapWindow = (page: Page) => page.getByRole("dialog", { name: "地图" });
const settingsWindow = (page: Page) => page.getByRole("dialog", { name: "设置" });
const frameWidth = async (page: Page): Promise<number> => Number(await page.locator("main.world").getAttribute("data-frame-width"));

async function backToCamp(page: Page): Promise<void> {
  if (dist(await position(page), CAMP) > CAMP_SAFE_M) await walkTo(page, CAMP, { arriveM: 4, timeoutMs: 90_000 });
}

test("按 M 打开地图（停在区域页，ISS-372）、再按 M 关闭；点小地图也能打开；区域地图与世界地图两页", async ({ page, request }) => {
  test.setTimeout(150_000);
  await page.setViewportSize(VIEWPORTS[0].size);
  await enterFreshWorld(page, request, ROLE);
  try {
    await page.keyboard.press("KeyM");
    await expect(mapWindow(page)).toBeVisible();
    // ISS-372：按 M 直接停在区域地图页，世界地图点页签切过去。
    await expect(mapWindow(page).locator("[data-screen='UI-MAP-002']")).toBeVisible();
    await mapWindow(page).getByRole("tab", { name: /世界地图/u }).click();
    await expect(mapWindow(page).locator("[data-screen='UI-MAP-001']")).toBeVisible();
    await expect(mapWindow(page).getByText("未知区域").first()).toBeVisible();
    await expect(mapWindow(page).getByRole("button", { name: "传送" })).toHaveCount(0);
    await page.keyboard.press("KeyM");
    await expect(mapWindow(page)).toBeHidden();

    await page.getByRole("button", { name: /打开地图/u }).click();
    await expect(mapWindow(page)).toBeVisible();
    await expect(mapWindow(page).locator("[data-screen='UI-MAP-002']")).toBeVisible();
    for (const vp of VIEWPORTS) {
      await page.setViewportSize(vp.size);
      await mapWindow(page).getByRole("tab", { name: /世界地图/u }).click();
      await shot(page, `wire-map-world-${vp.tag}`);
      await mapWindow(page).getByRole("tab", { name: /区域地图/u }).click();
      await expect(mapWindow(page).locator("[data-screen='UI-MAP-002'] [data-mark='exit']").first()).toBeVisible();
      await shot(page, `wire-map-region-${vp.tag}`);
    }
    await page.keyboard.press("KeyM");
    await expect(mapWindow(page)).toBeHidden();
  } finally {
    await backToCamp(page);
  }
});

test("设置：系统菜单进设置；切镜头远近后画框立即变化；焦点在下拉框里时 M 不开地图", async ({ page, request }) => {
  test.setTimeout(150_000);
  await page.setViewportSize(VIEWPORTS[0].size);
  await enterFreshWorld(page, request, ROLE);
  try {
    for (const vp of VIEWPORTS) {
      await page.setViewportSize(vp.size);
      await page.waitForTimeout(500);
      await shot(page, `wire-camera-standard-${vp.tag}`);
    }
    await page.setViewportSize(VIEWPORTS[0].size);
    const before = await frameWidth(page);
    // 右下系统按钮的“设置”直接开关设置窗口（06e94bcc 起，2026-12-25）；系统菜单（Esc）里的“设置”也能进。
    await page.getByTestId("hud-sys-settings").click();
    await expect(settingsWindow(page)).toBeVisible();
    await page.getByTestId("hud-sys-settings").click();
    await expect(settingsWindow(page)).toBeHidden();
    await page.keyboard.press("Escape");
    const menu = page.getByTestId("system-menu");
    await expect(menu).toBeVisible();
    await menu.getByRole("button", { name: "设置", exact: true }).click();
    await expect(menu).toBeHidden();
    await expect(settingsWindow(page)).toBeVisible();
    await shot(page, "wire-settings-graphics-1920x1080");
    await settingsWindow(page).getByRole("tab", { name: /操作/u }).click();
    // 账号项以服务端为准（P2-B16）：范围标“账号同步”（a9dc5106 起不再有“同步即将开放”）。
    await expect(settingsWindow(page).getByText("账号同步").first()).toBeVisible();
    await settingsWindow(page).getByRole("tab", { name: /镜头/u }).click();
    const select = settingsWindow(page).locator("[data-setting='camera_preset'] select");
    await select.selectOption("far");
    await expect(page.locator("main.world")).toHaveAttribute("data-camera-preset", "far");
    expect(await frameWidth(page), "远档画框更宽").toBeGreaterThan(before);
    await select.focus();
    await page.keyboard.press("KeyM");
    await expect(mapWindow(page)).toBeHidden();
    for (const vp of VIEWPORTS) {
      await page.setViewportSize(vp.size);
      await shot(page, `wire-settings-camera-${vp.tag}`);
    }
    await settingsWindow(page).getByRole("button", { name: "关闭" }).click();
    for (const vp of VIEWPORTS) {
      await page.setViewportSize(vp.size);
      await page.waitForTimeout(500);
      await shot(page, `wire-camera-far-${vp.tag}`);
    }
  } finally {
    await page.evaluate(() => window.localStorage.removeItem("shj.settings.device"));
    await backToCamp(page);
  }
});
