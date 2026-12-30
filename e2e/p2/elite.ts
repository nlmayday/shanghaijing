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

interface EffectTaken { readonly tick: number; readonly statusId: string; readonly sourceSkillId: string; readonly expiresAtUnixMs: number }
interface SkillHit { readonly tick: number; readonly skillId: string; readonly hpDamage: number }
type HeavyProbe = { __shjDebug?: { effectsTaken?: () => EffectTaken[]; hitsTaken?: () => SkillHit[] } };

/** 吃这一下重击的结果：按服务端事件分清“没打中”“打中没挂上眩晕”“挂上了”，HUD 另看（总指挥 2026-12-31）。 */
export interface HeavyOutcome {
  readonly hit: SkillHit | null;
  readonly stun: EffectTaken | null;
  /** 探针还没有状态记录（旧部署）。 */
  readonly noEffectLog: boolean;
}

const lastTickOf = (rows: readonly { readonly tick: number }[]): number => Math.max(0, ...rows.map((r) => r.tick));

/** 记下此刻两份记录的最大 tick，之后 heavyOutcome 只看更新的。 */
export async function heavyMark(page: Page): Promise<number> {
  const both = await page.evaluate(() => { const d = (window as unknown as HeavyProbe).__shjDebug; return [...(d?.hitsTaken?.() ?? []), ...(d?.effectsTaken?.() ?? [])]; });
  return lastTickOf(both);
}

/** 等到这次重击的伤害与眩晕记录出来（或超时），只看 sinceTick 之后、技能为 skillId 的。 */
export async function heavyOutcome(page: Page, skillId: string, statusId: string, sinceTick: number, timeoutMs: number): Promise<HeavyOutcome> {
  const read = (): Promise<HeavyOutcome> =>
    page.evaluate(([sk, st, since]) => {
      const d = (window as unknown as HeavyProbe).__shjDebug;
      const hit = (d?.hitsTaken?.() ?? []).find((h) => h.tick > since && h.skillId === sk) ?? null;
      const log = d?.effectsTaken?.();
      const stun = (log ?? []).find((e) => e.tick > since && e.statusId === st && e.sourceSkillId === sk) ?? null;
      return { hit, stun, noEffectLog: log === undefined };
    }, [skillId, statusId, sinceTick] as const);
  const end = Date.now() + timeoutMs;
  let out = await read();
  while (Date.now() < end && (out.hit === null || out.stun === null)) {
    await page.waitForTimeout(POLL_MS);
    out = await read();
  }
  return out;
}
