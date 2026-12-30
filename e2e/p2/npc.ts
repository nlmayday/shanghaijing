// 和 NPC 打交道（点 NPC 开服务菜单、在菜单里点任务行、翻完对白后接受或交付）。由 4-playtest 提出来共用（P2-C16）。
import { expect, type Page } from "@playwright/test";
import { dist, entities, position, walkTo, type Pos } from "../p1/world";
import { circle } from "../p1/map-data";

const ROW_WAIT_MS = 15_000;
const STAND_MATCH_M = 2;
/** 点 NPC 前站到离站位这么远的南侧：站在 NPC 身上时点击会落在自己身上，菜单打不开（2026-12-29 实跑）。 */
const NPC_STANDOFF_M = 3;
/** 点 NPC 时点在脚底上方这么多像素（身体中部）。 */
const NPC_BODY_LIFT_PX = 30;

/** 地图标记里 NPC 的站位（map.yaml markers 的 <npc>_stand）。 */
export function npcStand(mapId: string, npcId: string): Pos {
  const c = circle(mapId, "markers", `${npcId}_stand`);
  return { x: c.x, y: c.y };
}

/** 点世界里的一个点；liftPx 往上抬（点单位时点身体，和玩家一样，不点正脚底）。 */
export async function clickWorld(page: Page, at: Pos, liftPx = 0): Promise<void> {
  const p = await page.evaluate(({ x, y }) => window.__shjDebug?.screenAt?.(x, y) ?? null, at);
  if (p === null) throw new Error("调试对象没有 screenAt：部署带它的版本，或设 SHJ_LOCAL_DIST 用本机构建");
  await page.mouse.click(p.x, p.y - liftPx);
}

/** 走到站位旁点那里的 NPC，等服务菜单。 */
export async function openNpc(page: Page, stand: Pos): Promise<void> {
  if (await page.getByTestId("npc-menu").isVisible().catch(() => false)) await page.keyboard.press("Escape");
  await walkTo(page, { x: stand.x, y: stand.y - NPC_STANDOFF_M }, { arriveM: 1, timeoutMs: 120_000 });
  const npc = (await entities(page)).find((e) => e.kind !== "monster" && e.kind !== "player" && dist(e, stand) <= STAND_MATCH_M);
  if (npc === undefined) throw new Error(`站位 ${JSON.stringify(stand)} 旁没有 NPC，停在 ${JSON.stringify(await position(page))}`);
  await clickWorld(page, npc, NPC_BODY_LIFT_PX);
  await expect(page.getByTestId("npc-menu")).toBeVisible({ timeout: 15_000 });
}

/** 在站位的 NPC 菜单里点带 tag（可接、对话、可交付）的任务行，翻完对白后确认或选第一个选项。
 *  任务状态变化随推送到，行一时没出现就关了菜单重开再找。 */
export async function questRow(page: Page, stand: Pos, tag: string): Promise<void> {
  const deadline = Date.now() + ROW_WAIT_MS;
  for (;;) {
    if (!(await page.getByTestId("npc-menu").isVisible().catch(() => false))) await openNpc(page, stand);
    const row = page.getByTestId("npc-menu").getByRole("menuitem").filter({ hasText: tag }).first();
    if (await row.isVisible().catch(() => false)) {
      await row.click();
      break;
    }
    if (Date.now() > deadline) throw new Error(`NPC 菜单里没有“${tag}”行：${(await page.getByTestId("npc-menu").innerText()).replace(/\s+/gu, " ")}`);
    await page.keyboard.press("Escape");
    await page.waitForTimeout(1_500);
  }
  const talk = page.getByTestId("npc-quest-talk");
  await expect(talk).toBeVisible();
  for (let i = 0; i < 8; i += 1) {
    const next = talk.getByRole("button", { name: "继续" });
    if (!(await next.isVisible().catch(() => false))) break;
    await next.click();
  }
  const option = talk.locator(".npc-talk__options button").first();
  if (await option.isVisible().catch(() => false)) await option.click();
  else await talk.getByRole("button", { name: /接受任务|交付任务/u }).click();
  await expect(talk).toBeHidden({ timeout: 10_000 });
}
