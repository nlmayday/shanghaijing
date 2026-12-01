// 由 make e2e 产出的界面截图：写到仓库根目录的 reports/e2e/（.gitignore 的 /reports/ 覆盖，不进 git）。
import { mkdirSync } from "node:fs";
import { fileURLToPath } from "node:url";
import type { Page } from "@playwright/test";

export const SHOT_DIR = fileURLToPath(new URL("../../reports/e2e/", import.meta.url));

/** 两种基准尺寸：横屏手机与 PC（AGENTS.md §7）。 */
export const VIEWPORTS = [
  { tag: "844x390", size: { width: 844, height: 390 } },
  { tag: "1280x720", size: { width: 1280, height: 720 } },
] as const;

export async function shot(page: Page, name: string): Promise<void> {
  mkdirSync(SHOT_DIR, { recursive: true });
  await page.screenshot({ path: `${SHOT_DIR}${name}.png` });
}
