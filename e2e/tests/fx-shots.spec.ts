// 剑修技能表现截图（P1-F03）：打开开发页 #/dev/fx（真实世界场景加脚本化世界源），
// 逐个放 8 个技能，在预警、命中、持续区域的关键时刻截图到 reports/f03/（不进 git）。
// 用 Playwright 的假时钟逐段推进（动画与技能时间轴都跟着走），所以截图落在确定的时刻，不受截图耗时影响。
// 地址读 SHJ_WEB_URL（要指向开发构建，正式构建没有开发页）。
import { mkdirSync } from "node:fs";
import { dirname, resolve } from "node:path";
import { fileURLToPath } from "node:url";
import { expect, test, type Page } from "@playwright/test";
import { webBaseURL } from "./targets";

test.use({ baseURL: webBaseURL() });

const OUT = resolve(dirname(fileURLToPath(import.meta.url)), "..", "..", "reports", "f03");
const VIEWPORTS = [
  { name: "844x390", size: { width: 844, height: 390 } },
  { name: "1280x720", size: { width: 1280, height: 720 } },
] as const;
const SKILLS = ["qmj_a0", "qmj_a1", "qmj_a2", "qmj_a3", "qmj_s1", "qmj_s2", "qmj_q1", "qmj_q2"] as const;
/** 技能前摇（毫秒），与技能配置一致（服务端测试核对 playground-skills.json）。 */
const WINDUP: Readonly<Record<(typeof SKILLS)[number], number>> = { qmj_a0: 0, qmj_a1: 250, qmj_a2: 200, qmj_a3: 350, qmj_s1: 650, qmj_s2: 200, qmj_q1: 300, qmj_q2: 800 };
/** 命中后截图的时刻：提交之后多久（毫秒）。白闪在前 90 到 140 毫秒内，所以取得很近。 */
const HIT_SHOT_MS = 40;
const STEP_MS = 100;
const LOAD_TRIES = 200;
const SETTLE_MS = 1500;
const ZONE_TICK_AT_MS = 1100;

async function open(page: Page, size: { width: number; height: number }): Promise<void> {
  page.on("console", (m) => {
    if (m.type() === "error") console.log(`[page] ${m.text()}`);
  });
  page.on("pageerror", (e) => console.log(`[pageerror] ${e.message}`));
  await page.clock.install();
  await page.setViewportSize(size);
  await page.goto("/#/dev/fx");
  const first = page.locator('[data-skill="qmj_a0"]');
  for (let i = 0; i < LOAD_TRIES && !(await first.isVisible()); i += 1) {
    await page.clock.runFor(STEP_MS);
    await page.waitForTimeout(STEP_MS);
  }
  await expect(first).toBeVisible();
  await page.clock.runFor(SETTLE_MS);
}

for (const vp of VIEWPORTS) {
  test(`${vp.name}：8 个技能逐个放，预警、命中与区域截图`, async ({ page }) => {
    mkdirSync(OUT, { recursive: true });
    await open(page, vp.size);
    const shot = (name: string): Promise<Buffer> => page.screenshot({ path: resolve(OUT, `${vp.name}-${name}.png`) });
    for (const id of SKILLS) {
      const windup = WINDUP[id];
      await page.locator(`[data-skill="${id}"]`).click();
      if (windup > 0) {
        await page.clock.runFor(Math.round(windup / 2));
        await shot(`${id}-telegraph`);
        await page.clock.runFor(Math.round(windup / 2));
      }
      await page.clock.runFor(HIT_SHOT_MS);
      await shot(`${id}-hit`);
      if (id === "qmj_q2") {
        await page.clock.runFor(ZONE_TICK_AT_MS - HIT_SHOT_MS);
        await shot(`${id}-zone-tick`);
      }
      await page.clock.runFor(SETTLE_MS);
    }
  });
}
