// 刷掉落用的打怪循环（P2-C16 第 8 步）：只挑指定模板的怪打（草谷带只打狐灵 m101，避开山魈 m102），
// 被别的怪打就先还手；离开猎区（含倒下复活在营地）就走回去；倒下太多次带着明确原因失败，不空转到超时。
import { type Page } from "@playwright/test";
import { ensureAlive } from "../tests/world-entry";
import { dist, entities, pickMonster, position, walkTo, type DebugEntity, type Pos } from "../p1/world";

export interface HuntOptions {
  readonly area: Pos;
  /** 只打这些模板。 */
  readonly templates: readonly string[];
  /** 离 area 多远以内的怪才挑（米）。 */
  readonly radiusM: number;
  readonly timeoutMs: number;
  /** 允许倒下几次（复活后接着打）；超过就失败。 */
  readonly maxDeaths: number;
}

const POLL_MS = 300;
const IDLE_MS = 1_000;
const WALK_MS = 180_000;
const ARRIVE_M = 4;

/** 离猎区超过这么远（米，在挑怪半径之外）就先走回去：复活点在营地（2026-12-31 实跑复活后原地空转到超时）。 */
const AWAY_M = 5;
/** 正在打我的非目标怪（最近受伤记录里的来源）离我这么近就先还手，不然站着挨打（山魈会主动攻击）。 */
const ATTACKER_M = 4;
/** 看最近几条受伤记录。 */
const ATTACKER_RECENT = 3;

const isDown = async (page: Page): Promise<boolean> => (await page.getByTestId("hud-self").getAttribute("data-alive")) === "false";

async function nearestPrey(page: Page, o: HuntOptions): Promise<DebugEntity | undefined> {
  const me = await position(page);
  return (await entities(page))
    .filter((e) => e.kind === "monster" && e.alive && o.templates.includes(e.templateId) && dist(e, o.area) <= o.radiusM)
    .sort((a, b) => dist(a, me) - dist(b, me))[0];
}

/** 最近打过我、还活着、就在身边的怪（不论模板）。 */
async function attackerNearby(page: Page): Promise<DebugEntity | undefined> {
  const recent = new Set((await page.evaluate(() => window.__shjDebug?.hitsTaken?.() ?? [])).slice(-ATTACKER_RECENT).map((h) => h.sourceId));
  const me = await position(page);
  return (await entities(page)).find((e) => e.kind === "monster" && e.alive && recent.has(e.id) && dist(e, me) <= ATTACKER_M);
}

/** 挑指定模板的怪普攻，直到 done() 为真；倒下就复活走回 area。 */
export async function huntUntil(page: Page, done: () => Promise<boolean>, o: HuntOptions): Promise<void> {
  const deadline = Date.now() + o.timeoutMs;
  let deaths = 0;
  let preyId: string | null = null;
  while (!(await done())) {
    if (Date.now() > deadline) throw new Error(`打了 ${Math.round(o.timeoutMs / 1000)} 秒也没等到预期结果（倒下 ${deaths} 次）`);
    if (await isDown(page)) {
      deaths += 1;
      if (deaths > o.maxDeaths) throw new Error(`角色倒下 ${deaths} 次，超过允许的 ${o.maxDeaths} 次`);
      await ensureAlive(page);
      await walkTo(page, o.area, { arriveM: ARRIVE_M, timeoutMs: WALK_MS });
      preyId = null;
      continue;
    }
    const current = preyId === null ? undefined : (await entities(page)).find((e) => e.id === preyId && e.alive);
    if (current === undefined) {
      if (dist(await position(page), o.area) > o.radiusM + AWAY_M) {
        await walkTo(page, o.area, { arriveM: ARRIVE_M, timeoutMs: WALK_MS });
        continue;
      }
      const prey = (await attackerNearby(page)) ?? (await nearestPrey(page, o));
      if (prey === undefined) {
        preyId = null;
        await page.waitForTimeout(IDLE_MS);
        continue;
      }
      preyId = prey.id;
      const picked = await pickMonster(page, prey.id).then(() => true, () => false);
      if (!picked) {
        preyId = null;
        continue;
      }
      await page.keyboard.press("Space");
    }
    await page.waitForTimeout(POLL_MS);
  }
}
