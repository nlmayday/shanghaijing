// 真实浏览器量测 HUD 遮挡（P1-C14，ISS-156；P1-C09 只断言了 hud-layout.ts 的布局规格）：
// 常驻 HUD 元素合计遮挡不超过画面 35%（固定像素后 1920×1080 不超过 15%），画面中央 60% 区域内没有常驻元素。
// 用开发构建的模拟世界页（不需要账号，也不连服务端）；临时元素（重连横幅、取消区）和调试面板不算常驻。
import { expect, test } from "@playwright/test";
import { VIEWPORTS } from "../tests/shots";
import { webBaseURL } from "../tests/targets";

test.use({ baseURL: webBaseURL() });

const MAX_COVER = 0.35;
/** 固定像素布局下 1920×1080 的上限（同 hud-layout.test.ts 的 MAX_COVER_RATIO_1080）。 */
const MAX_COVER_1080 = 0.15;
const CENTER_FRACTION = 0.6;
/** hud-layout.ts 里标 transient 的格。 */
const TRANSIENT = ["hud-slot-net-banner", "hud-slot-recall-bar", "hud-slot-loot-list", "hud-slot-skill-cancel"] as const;
/** 量测网格步长（像素）。 */
const GRID_PX = 4;

interface Measure {
  readonly cover: number;
  readonly inCenter: readonly string[];
  readonly measured: readonly string[];
}

/** 至少要量到这些常驻格，否则说明页面没渲染出 HUD，量出的 0% 没有意义。 */
const MUST_MEASURE = ["hud-slot-self", "hud-slot-target-cycle", "hud-slot-minimap", "hud-slot-skill-basic", "hud-slot-net"] as const;

for (const vp of VIEWPORTS) {
  const maxCover = vp.size.width === 1920 && vp.size.height === 1080 ? MAX_COVER_1080 : MAX_COVER;
  test(`${vp.tag} 常驻 HUD 遮挡不超过 ${maxCover * 100}%，中央 60% 无常驻元素`, async ({ page }) => {
    await page.setViewportSize(vp.size);
    await page.goto("/#/world?units=0&mock=1");
    await expect(page.getByTestId("hud-self").getByRole("progressbar", { name: "生命" })).toBeVisible({ timeout: 20_000 });
    await expect(page.getByTestId("world-debug")).toBeHidden();
    const m: Measure = await page.evaluate(
      ({ transient, grid, center }) => {
        const slots = Array.from(document.querySelectorAll<HTMLElement>('[data-testid^="hud-slot-"]')).filter((el) => !transient.includes(el.dataset["testid"] ?? ""));
        // 每格按它在页面上的实际矩形算（格子可能比画出来的内容大，量出的遮挡偏保守）。
        const rects = slots.flatMap((el) => {
          const r = el.getBoundingClientRect();
          const style = getComputedStyle(el);
          if (r.width === 0 || r.height === 0 || style.visibility === "hidden" || style.display === "none") return [];
          return [{ id: el.dataset["testid"] ?? "", r }];
        });
        const w = window.innerWidth;
        const h = window.innerHeight;
        let covered = 0;
        let total = 0;
        for (let y = grid / 2; y < h; y += grid) {
          for (let x = grid / 2; x < w; x += grid) {
            total++;
            if (rects.some(({ r }) => x >= r.left && x < r.right && y >= r.top && y < r.bottom)) covered++;
          }
        }
        const cx0 = (w * (1 - center)) / 2;
        const cy0 = (h * (1 - center)) / 2;
        const inCenter = rects.filter(({ r }) => r.left < w - cx0 && r.right > cx0 && r.top < h - cy0 && r.bottom > cy0).map(({ id }) => id);
        return { cover: covered / total, inCenter, measured: rects.map(({ id }) => id) };
      },
      { transient: [...TRANSIENT] as string[], grid: GRID_PX, center: CENTER_FRACTION },
    );
    expect(m.measured, "量到的常驻 HUD 格").toEqual(expect.arrayContaining([...MUST_MEASURE]));
    console.info(`[${vp.tag}] 常驻 HUD 遮挡 ${(m.cover * 100).toFixed(1)}%，量了 ${m.measured.length} 格`);
    expect(m.cover, `常驻 HUD 遮挡比例 ${(m.cover * 100).toFixed(1)}%`).toBeLessThanOrEqual(maxCover);
    expect(m.inCenter, "中央 60% 区域内的常驻元素").toEqual([]);
  });
}
