// P2-C04：穿戴后面板的变化量与对比面板预告的一致（两处都读服务端）。
// 新号走完教学（教学里穿上了武器），在角色窗口卸下武器，背包里悬停它取服务端对比（空位对比），
// 记下对比行（属性 ID 与差值，data-stat、data-delta）和自己的属性原值（__shjDebug.stats()，键为 StatID），
// 双击穿上，等属性推送后逐项对照：每一行预告的差值等于实际变化，实际变了的属性都在预告里。
// 不需要 GM，不借号（新号由玩家注册流程建，不是 is_test）。
import { expect, test, type Page } from "@playwright/test";
import { LOCAL_DIST_LAUNCH_ARGS, localDistDir, serveLocalDist } from "../tests/local-dist";
import { webBaseURL } from "../tests/targets";
import { enterFreshWorld } from "../tests/tutorial-run";
import { ensureAlive } from "../tests/world-entry";

test.use({ baseURL: webBaseURL(), ...(localDistDir() === null ? {} : { launchOptions: { args: [...LOCAL_DIST_LAUNCH_ARGS] } }) });
test.beforeEach(async ({ context }) => serveLocalDist(context));

const ROLE = "p2-equip";

interface Holding {
  readonly id: string;
  readonly templateId: string;
  readonly location: string;
}
interface Row {
  readonly stat: string;
  readonly delta: number;
}

const holdings = (page: Page): Promise<readonly Holding[]> =>
  page.evaluate(() => (window as unknown as { __shjAsset: { snapshot(): { holdings?: readonly Holding[] } } }).__shjAsset.snapshot().holdings ?? []);
const stats = (page: Page): Promise<Readonly<Record<string, number>>> =>
  page.evaluate(() => (window as unknown as { __shjDebug: { stats?: () => Record<string, number> } }).__shjDebug.stats?.() ?? {});

/** 只在有窗口或系统菜单开着时按 Esc：什么都没开时 Esc 会打开系统菜单，挡住后面的点击（2026-12-27 实跑）。 */
async function closeWindows(page: Page): Promise<void> {
  const open = page.locator('.ui-window, [data-testid="system-menu"]');
  for (let i = 0; i < 6 && (await open.first().isVisible().catch(() => false)); i += 1) {
    await page.keyboard.press("Escape");
    await page.waitForTimeout(150);
  }
  await expect(open.first()).toBeHidden();
}

test("穿上武器后属性的变化等于对比预告的差值", async ({ page, request }) => {
  test.setTimeout(240_000);
  await page.setViewportSize({ width: 1920, height: 1080 });
  await enterFreshWorld(page, request, ROLE);
  await ensureAlive(page);
  expect(Object.keys(await stats(page)).length, "探针没有 stats()：部署带它的版本，或设 SHJ_LOCAL_DIST 用本机构建").toBeGreaterThan(0);
  const weapon = (await holdings(page)).find((h) => h.location === "EQUIPPED");
  expect(weapon, "教学之后应穿着武器").toBeDefined();
  const weaponId = weapon?.id ?? "";

  // 卸下：角色窗口双击已穿的那一格。
  await closeWindows(page);
  await page.keyboard.press("KeyC");
  const slot = page.locator(".char__slot").filter({ has: page.locator('.ui-slot[data-state="ready"]') }).first();
  await expect(slot).toBeVisible();
  await slot.locator("*").first().dblclick();
  await expect.poll(async () => (await holdings(page)).find((h) => h.id === weaponId)?.location, { message: "卸下后武器应回背包" }).toBe("BAG");
  await closeWindows(page);

  // 悬停取服务端对比。
  await page.keyboard.press("KeyB");
  const cell = page.getByTestId("bag-grid").locator(`[data-item-id="${weaponId}"] button`).first();
  await expect(cell).toBeVisible();
  await cell.hover();
  const rowsLoc = page.getByRole("tooltip").locator(".ui-compare__row[data-stat]");
  await expect(rowsLoc.first(), "悬停后提示里应有服务端对比行").toBeVisible({ timeout: 10_000 });
  const rows: Row[] = await rowsLoc.evaluateAll((els) => els.map((e) => ({ stat: e.getAttribute("data-stat") ?? "", delta: Number(e.getAttribute("data-delta")) })));
  const before = await stats(page);

  // 穿上，等属性推送。
  await cell.dblclick();
  await expect.poll(async () => (await holdings(page)).find((h) => h.id === weaponId)?.location, { message: "双击后武器应穿上" }).toBe("EQUIPPED");
  await expect.poll(async () => JSON.stringify(await stats(page)), { message: "穿上后属性应有推送变化" }).not.toBe(JSON.stringify(before));
  const after = await stats(page);

  const report = { rows, before, after };
  test.info().annotations.push({ type: "对照", description: JSON.stringify(report) });
  for (const r of rows) expect((after[r.stat] ?? 0) - (before[r.stat] ?? 0), `${r.stat}：预告 ${r.delta}，前 ${before[r.stat]}，后 ${after[r.stat]}`).toBe(r.delta);
  const promised = new Set(rows.map((r) => r.stat));
  const changed = Object.keys({ ...before, ...after }).filter((k) => (after[k] ?? 0) !== (before[k] ?? 0));
  expect(changed.filter((k) => !promised.has(k)), `实际变了但对比没预告的属性；对照 ${JSON.stringify(report)}`).toEqual([]);
});
