// 客户端冒烟（P0-C12，试玩 G10）：样张页与世界原型页能打开，关键元素存在。
import { expect, test } from "@playwright/test";
import { webBaseURL } from "./targets";

test.use({ baseURL: webBaseURL() });

const CONTROLS = ["button", "panel", "item-slot", "toast", "confirm", "tabs", "progress"] as const;
const MIN_STATES = 5;

const VIEWPORTS = [
  { name: "844×390", size: { width: 844, height: 390 }, mode: "mobile" },
  { name: "1280×720", size: { width: 1280, height: 720 }, mode: "pc" },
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

test("世界页 #/world?units=50：画布存在，调试层能读到角色位置", async ({ page }) => {
  await page.setViewportSize({ width: 844, height: 390 });
  await page.goto("/#/world?units=50");
  await expect(page.getByTestId("world-canvas")).toBeVisible();
  await expect(page.getByTestId("world-units")).toHaveValue("50");
  const debug = page.getByTestId("world-debug");
  await expect(debug).toBeVisible();
  const x = Number(await debug.getAttribute("data-x"));
  const y = Number(await debug.getAttribute("data-y"));
  expect(Number.isFinite(x), "角色 x 坐标").toBe(true);
  expect(Number.isFinite(y), "角色 y 坐标").toBe(true);
});
