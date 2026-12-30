// P2-C16 GM 步骤共用的境界窗口操作（UI-REALM-001，快捷键 K，panel-keys.json）。
// 技能槽是否开放看功法页的装配栏：技能栏上没开放的技能位按 P2-C17 当物品格用，不显示锁（use-hotbar-cells.tsx）。
import { expect, type Locator, type Page } from "@playwright/test";
import { ensureAlive } from "../tests/world-entry";

const UI_MS = 15_000;

export async function openRealm(page: Page, tab: "境界" | "功法"): Promise<void> {
  // 境界窗口的两个页签（UI-REALM-001 的 data-screen 只在境界页签上，按页签判断窗口开着没有）。
  const tabEl = page.getByRole("tab", { name: tab, exact: true });
  if (!(await tabEl.isVisible().catch(() => false))) await page.keyboard.press("KeyK");
  await expect(tabEl).toBeVisible({ timeout: UI_MS });
  await tabEl.click();
}

/**
 * 关掉开着的窗口：点各窗口的关闭钮，系统菜单点“继续游戏”。不按 Esc：倒下或没有窗口时 Esc 会打开系统菜单并留到下一步
 * （后端 2026-12-31 实跑，第 9 步的点击被系统菜单挡住）。
 */
export async function closeWindows(page: Page): Promise<void> {
  const menu = page.locator(".system-menu");
  if (await menu.isVisible().catch(() => false)) await menu.getByRole("button", { name: "继续游戏" }).click();
  const close = page.locator(".ui-window .ui-panel__close:visible");
  for (let i = 0; i < 6 && (await close.count()) > 0; i += 1) await close.first().click();
}

/** 每一步开头：系统菜单关着、窗口关着、人活着（上一步可能被怪打倒）。 */
export async function readyForStep(page: Page): Promise<void> {
  await closeWindows(page);
  await ensureAlive(page);
  await closeWindows(page);
}

/** 功法页装配栏里写着“<节点>解锁”的锁定槽（loc.ui.art.slot_locked）。 */
export function lockedSlot(page: Page, nodeLabel: string): Locator {
  return page.locator(`[data-testid="art-slot"][data-locked][aria-label="${nodeLabel}解锁"]`);
}
