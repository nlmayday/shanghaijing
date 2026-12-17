// 开头回到 w01 出生点（2026-12-17）：账号会留着上一轮的状态（甲上次停在山海城 (102,28)），
// 2-solo、diag-drift 默认人在青丘外围营地。不在 w01 就先从山海城东南门走回来，再进营地到出生点。
import { expect, type Page } from "@playwright/test";
import { SPAWN } from "./w01";
import { dist, position, walkLine, walkTo, type Pos } from "./world";

const W01_NAME = "青丘外围";
const TOWN_NAME = "山海城";

/** 山海城里走到东南门 gate_sh_qh (150,20) 的街道点（与拍摄走过的路线一致）：中央广场、主街、门内、门圈中心。 */
const TOWN_TO_QH: readonly Pos[] = [
  { x: 80, y: 74 },
  { x: 116, y: 50 },
  { x: 142, y: 27 },
  { x: 150, y: 20 },
];

/** 从 p 出发要走的城内路段：从离 p 最近的街道点起往门走。 */
export function townRouteFrom(p: Pos): Pos[] {
  let best = 0;
  TOWN_TO_QH.forEach((q, i) => {
    if (dist(p, q) < dist(p, TOWN_TO_QH[best] as Pos)) best = i;
  });
  return TOWN_TO_QH.slice(best);
}

export async function mapName(page: Page): Promise<string> {
  return ((await page.getByTestId("hud-map-name").textContent()) ?? "").trim();
}

/** 确认人在 w01 出生点附近：在山海城就走东南门出城；别的地图直接报错，不在错的地图上跑用例。 */
export async function ensureAtW01Spawn(page: Page): Promise<void> {
  if ((await mapName(page)) === TOWN_NAME) {
    for (const q of townRouteFrom(await position(page))) await walkLine(page, q, { arriveM: q === TOWN_TO_QH[TOWN_TO_QH.length - 1] ? 0.8 : 2, timeoutMs: 90_000 });
    await expect.poll(() => mapName(page), { timeout: 20_000, message: "过山海城东南门后没有回到青丘外围" }).toBe(W01_NAME);
  }
  const name = await mapName(page);
  if (name !== W01_NAME) throw new Error(`账号在「${name}」，用例要从青丘外围出生点开始`);
  await walkTo(page, SPAWN, { arriveM: 3, timeoutMs: 120_000 });
}
