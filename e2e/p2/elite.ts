// P2-C16 第 13 步：精英青丘妖卫的重击预警与躲避。预警画在画布上，按开发探针 __shjDebug.casts() 读施法与预警形状
// （web/src/world/debug-probe.ts，只在开发与 devhost 构建里有）；侧移方向取扇形朝向的垂直方向。
import { expect, type Page } from "@playwright/test";
import { entities, failIfDown, holdKeys, keysToward, position, type DebugEntity, type Pos } from "../p1/world";

export interface CastShape {
  readonly kind: string;
  readonly x: number;
  readonly y: number;
  readonly facingDeg: number;
  readonly radiusM: number;
  readonly angleDeg: number;
}

export interface DebugCast {
  readonly casterId: string;
  readonly templateId: string;
  readonly skillId: string;
  readonly heavy: boolean;
  readonly windupRemainingMs: number;
  readonly shape: CastShape | null;
}

/** 侧移多远（米）：扇形张角内离顶点几米的人往垂直方向走这么远就出了扇形。 */
const SIDESTEP_M = 4;
/** 侧移按住方向键多久（毫秒），要短于前摇。 */
const SIDESTEP_MS = 900;
const POLL_MS = 100;
const DEG = Math.PI / 180;

export async function casts(page: Page): Promise<readonly DebugCast[]> {
  return page.evaluate(() => (window as unknown as { __shjDebug?: { casts?: () => DebugCast[] } }).__shjDebug?.casts?.() ?? []);
}

/** 这只怪正在放的重型技能（有预警形状的）；没有为 null。 */
export async function heavyCastOf(page: Page, casterId: string): Promise<DebugCast | null> {
  return (await casts(page)).find((c) => c.casterId === casterId && c.heavy && c.shape !== null) ?? null;
}

/** 往扇形朝向的垂直方向侧移（两侧挑离顶点更远的一侧）。 */
export async function sidestep(page: Page, shape: CastShape): Promise<Pos[]> {
  const me = await position(page);
  const px = -Math.sin(shape.facingDeg * DEG);
  const py = Math.cos(shape.facingDeg * DEG);
  const a = { x: me.x + px * SIDESTEP_M, y: me.y + py * SIDESTEP_M };
  const b = { x: me.x - px * SIDESTEP_M, y: me.y - py * SIDESTEP_M };
  const far = (p: Pos): number => Math.hypot(p.x - shape.x, p.y - shape.y);
  return holdKeys(page, keysToward(me, far(a) >= far(b) ? a : b, 0.2), SIDESTEP_MS);
}

/** 等这次施法结束（探针里这只怪不再施法）。 */
export async function castEnded(page: Page, casterId: string, timeoutMs = 5_000): Promise<void> {
  await expect.poll(async () => (await casts(page)).some((c) => c.casterId === casterId), { timeout: timeoutMs, intervals: [POLL_MS] }).toBe(false);
}

export async function aliveTemplate(page: Page, templateId: string): Promise<DebugEntity | undefined> {
  return (await entities(page)).find((e) => e.kind === "monster" && e.templateId === templateId && e.alive);
}

export async function waitPoll(page: Page): Promise<void> {
  await failIfDown(page);
  await page.waitForTimeout(POLL_MS);
}
