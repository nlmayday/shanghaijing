// 由 make e2e 产出的界面截图：写到仓库根目录的 reports/e2e/（.gitignore 的 /reports/ 覆盖，不进 git）。
import { mkdirSync } from "node:fs";
import { fileURLToPath } from "node:url";
import type { Page } from "@playwright/test";

export const SHOT_DIR = fileURLToPath(new URL("../../reports/e2e/", import.meta.url));

/** 两种基准尺寸：PC 1920×1080 与最小支持的 1280×720（AGENTS.md §7，2026-12-01 PC 优先；手机尺寸归 P9）。 */
export const VIEWPORTS = [
  { tag: "1920x1080", size: { width: 1920, height: 1080 } },
  { tag: "1280x720", size: { width: 1280, height: 720 } },
] as const;

/** 截图前等页面上的美术图都加载完（立绘、主视觉按需懒加载，不等会截到空底）；最多等 timeoutMs。 */
async function artSettled(page: Page, timeoutMs = 10_000): Promise<void> {
  await page
    .waitForFunction(
      () =>
        document.querySelectorAll('.ui-art[data-asset-state="loading"]').length === 0 &&
        Array.from(document.images).every((img) => img.complete),
      undefined,
      { timeout: timeoutMs },
    )
    .catch(() => undefined);
}

export async function shot(page: Page, name: string): Promise<void> {
  mkdirSync(SHOT_DIR, { recursive: true });
  await artSettled(page);
  await page.screenshot({ path: `${SHOT_DIR}${name}.png` });
}
