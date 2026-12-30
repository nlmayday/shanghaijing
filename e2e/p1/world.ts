// 世界页的读数与操作：坐标读调试面板（data-x、data-y），实体、自身、连接、死亡 tick 读只读调试对象 window.__shjDebug
// （只在开发与 devhost 构建里有）；生命、灵力、目标框读 HUD。断言都读这些，不比截图。
import { expect, type Page } from "@playwright/test";
import { campWaypoints } from "./w01";

export interface Pos {
  readonly x: number;
  readonly y: number;
}

export interface DebugSelf extends Pos {
  readonly id: string;
  readonly name: string;
  readonly hp: number;
  readonly hpMax: number;
  readonly alive: boolean;
}

export interface DebugEntity extends Pos {
  readonly id: string;
  readonly kind: "player" | "monster" | "other";
  readonly name: string;
  readonly templateId: string;
  readonly hp: number;
  readonly hpMax: number;
  readonly alive: boolean;
}

export interface DebugDeath {
  readonly id: string;
  readonly tick: number;
}

interface ShjDebug {
  self(): DebugSelf | null;
  entities(): readonly DebugEntity[];
  net(): string;
  deaths(): readonly DebugDeath[];
  corrections(): readonly Correction[];
  /** 最近发出的移动消息（部署了带它的版本才有）：上报点、未取整的微米位置、当时的腿；atMs 是页面 performance.now()。 */
  sends?(): readonly SentMove[];
  /** 本人最近 20 次受伤（部署了带它的版本才有）。 */
  hitsTaken?(): readonly HitTaken[];
  /** 本地预测的实时位置（部署了带它的版本才有）。 */
  predicted?(): Pos | null;
  /** 本人最近 30 条资源同步（部署了带它的版本才有）。 */
  resourceSyncs?(): readonly { tick: number; hp: number; mp: number; mpMax: number }[];
  /** 当前教学的一步与世界标记坐标（米）；没有教学时为 null（部署了带它的版本才有）。 */
  tutorial?(): DebugTutorial | null;
  /** 世界坐标（米）在页面上的位置（像素）（部署了带它的版本才有）。 */
  screenAt?(x: number, y: number): Pos | null;
}

export interface DebugTutorial {
  readonly stepId: string;
  readonly index: number;
  readonly total: number;
  readonly markers: readonly (Pos & { readonly id: string })[];
}

export interface HitTaken {
  readonly tick: number;
  readonly sourceId: string;
  readonly sourceKind: string | null;
  readonly templateId: string | null;
  readonly sourceX: number | null;
  readonly sourceY: number | null;
  readonly selfX: number;
  readonly selfY: number;
  readonly hpDamage: number;
  readonly lethal: boolean;
  /** 技能、效果、伤害类型（2026-12-31 起的版本才有；持续区域的跳伤 damageType 为 PERSISTENT）。 */
  readonly skillId?: string;
  readonly effectId?: string;
  readonly damageType?: string;
}

declare global {
  interface Window {
    __shjDebug?: ShjDebug;
  }
}

const NO_PROBE = "页面没有 window.__shjDebug：只有开发与 devhost 构建带它，确认部署的是带调试对象的版本（P1-C14）";
const STEER_MS = 300;
const SAMPLE_MS = 100;

export const dist = (a: Pos, b: Pos): number => Math.hypot(a.x - b.x, a.y - b.y);

/**
 * 本人位置（米）：优先读调试对象的本地预测实时位置；旧版本没有时退回调试面板的 data-x/y
 * （面板 250 毫秒才刷新一次，按 4.5 米/秒最多落后约 1 米，量停步与滑动不准）。
 */
export async function position(page: Page): Promise<Pos> {
  const live = await page.evaluate(() => window.__shjDebug?.predicted?.() ?? null);
  if (live !== null) return { x: live.x, y: live.y };
  const debug = page.getByTestId("world-debug");
  return { x: Number(await debug.getAttribute("data-x")), y: Number(await debug.getAttribute("data-y")) };
}

/** 世界会话建好后才挂调试对象（HUD 可能先出现）：最多等这么久。 */
const PROBE_WAIT_MS = 10_000;
/** 按固定间隔轮询（默认按帧轮询，世界页渲染繁忙时会被拖住）。 */
const PROBE_POLL_MS = 100;

async function ensureProbe(page: Page): Promise<void> {
  const ok = await page
    .waitForFunction(() => window.__shjDebug !== undefined, undefined, { timeout: PROBE_WAIT_MS, polling: PROBE_POLL_MS })
    .then(() => true)
    .catch(() => false);
  if (!ok) throw new Error(NO_PROBE);
}

export async function debugSelf(page: Page): Promise<DebugSelf> {
  await ensureProbe(page);
  const self = await page.evaluate(() => window.__shjDebug?.self() ?? null);
  if (self === null) throw new Error("调试对象还没有自身状态（未收到首个快照）");
  return self;
}

export async function entities(page: Page): Promise<readonly DebugEntity[]> {
  await ensureProbe(page);
  return page.evaluate(() => window.__shjDebug?.entities() ?? []);
}

export async function deaths(page: Page): Promise<readonly DebugDeath[]> {
  await ensureProbe(page);
  return page.evaluate(() => window.__shjDebug?.deaths() ?? []);
}

/** 一条位置纠正；x、y（米）、facingMdeg、lastAcceptedSeq、t（页面 performance.now()）是 2026-12-18 起的诊断读数。 */
export interface Correction {
  readonly tick: number;
  readonly reason: string;
  readonly errorM: number;
  readonly action: string;
  readonly x?: number;
  readonly y?: number;
  readonly facingMdeg?: number;
  readonly lastAcceptedSeq?: number;
  readonly t?: number;
}

export interface SentMove {
  readonly atMs: number;
  readonly seq: number;
  readonly kind: string;
  readonly reported: { readonly xMm: number; readonly yMm: number };
  readonly angleMdeg?: number;
  readonly facingMdeg?: number;
  readonly posUm: { readonly x: number; readonly y: number };
  readonly leg: { readonly startMm: { readonly x: number; readonly y: number }; readonly angleMdeg: number; readonly distUm: number } | null;
}

/** 本人位置纠正记录（第 6 步失败时附在消息里，看是哪种原因被拉回）。 */
export async function corrections(page: Page): Promise<readonly Correction[]> {
  await ensureProbe(page);
  return page.evaluate(() => window.__shjDebug?.corrections() ?? []);
}

/** 本人最近受到的伤害，倒下时写进失败信息（第 13 步查谁打死的）；旧版本没有这项时给出说明。 */
export async function hitsTaken(page: Page): Promise<string> {
  await ensureProbe(page);
  const hits = await page.evaluate(() => window.__shjDebug?.hitsTaken?.() ?? null);
  if (hits === null) return "（部署的版本还没有受伤记录）";
  return hits.map((h) => `tick ${h.tick} 来源 ${h.sourceId}（${h.templateId ?? h.sourceKind ?? "不在视野"}${h.sourceX === null ? "" : ` @${h.sourceX.toFixed(1)},${h.sourceY?.toFixed(1)}`}）本人 @${h.selfX.toFixed(1)},${h.selfY.toFixed(1)} 伤害 ${h.hpDamage}${h.lethal ? " 致死" : ""}`).join("；");
}

/** 本人最近收到的资源同步（tick、生命、灵力），第 11 步灵力不涨时写进失败信息交给后端。 */
export async function resourceSyncs(page: Page): Promise<string> {
  await ensureProbe(page);
  const syncs = await page.evaluate(() => window.__shjDebug?.resourceSyncs?.() ?? null);
  if (syncs === null) return "（部署的版本还没有资源同步记录）";
  return syncs.map((s) => `tick ${s.tick} 生命 ${s.hp} 灵力 ${s.mp}/${s.mpMax}`).join("；") || "（这段时间没收到本人的资源同步）";
}

/** 倒下时身边多少米内的怪写进失败信息。 */
const AROUND_M = 12;

/** 身边的活怪（模板、坐标、生命），倒下时写进失败信息。 */
export async function monstersAround(page: Page, at: Pos): Promise<string> {
  const near = (await entities(page)).filter((e) => e.kind === "monster" && e.alive && dist(e, at) <= AROUND_M);
  if (near.length === 0) return `${AROUND_M} 米内没有活怪`;
  return near.map((e) => `${e.templateId}#${e.id} @${e.x.toFixed(1)},${e.y.toFixed(1)} 生命 ${e.hp}/${e.hpMax}`).join("；");
}

/** 点地前身边多少米内不能有活怪：点到怪身上会变成选中与普攻，不是点地（2026-12-17 第 7 步，狐灵追到西崖 1.6 米处）。 */
const CLEAR_OF_MONSTERS_M = 10;

/**
 * 依次走到候选点，停下后身边 CLEAR_OF_MONSTERS_M 米内没有活怪就留在那里并返回该点；全都有怪就报错（带身边怪的清单）。
 * 用在点地、按屏幕方向点击之前。
 */
export async function standClearOfMonsters(page: Page, candidates: readonly Pos[]): Promise<Pos> {
  let last = "";
  for (const at of candidates) {
    await walkTo(page, at, { arriveM: 1.5, timeoutMs: 90_000 });
    await page.waitForTimeout(1_500);
    const here = await position(page);
    const near = (await entities(page)).filter((e) => e.kind === "monster" && e.alive && dist(e, here) <= CLEAR_OF_MONSTERS_M);
    if (near.length === 0) return at;
    last = `${at.x},${at.y}：${await monstersAround(page, here)}`;
  }
  throw new Error(`找不到身边 ${CLEAR_OF_MONSTERS_M} 米内没有怪的点：${last}`);
}

/** 连接状态（net 层 ConnectionStatus：online、reconnecting、session-lost 等）。 */
export async function netStatus(page: Page): Promise<string> {
  await ensureProbe(page);
  return page.evaluate(() => window.__shjDebug?.net() ?? "");
}

export async function monsterById(page: Page, id: string): Promise<DebugEntity | undefined> {
  return (await entities(page)).find((e) => e.id === id);
}

/** 自身生命与灵力（HUD 左上数值条，服务端原值）。 */
export async function selfBars(page: Page): Promise<{ readonly hp: number; readonly hpMax: number; readonly mp: number }> {
  const self = page.getByTestId("hud-self");
  const num = async (name: string, attr: string): Promise<number> => Number(await self.getByRole("progressbar", { name }).getAttribute(attr));
  return { hp: await num("生命", "aria-valuenow"), hpMax: await num("生命", "aria-valuemax"), mp: await num("灵力", "aria-valuenow") };
}

/** 目标框的生命；没有目标时为 null。 */
export async function targetHp(page: Page): Promise<{ readonly hp: number; readonly hpMax: number } | null> {
  // 一次 DOM 查询读完：先数再读会撞上目标框在两次调用之间消失（目标死了或被取消），getAttribute 就一直等到用例超时（2026-12-17 第 11 步卡死）。
  return page.evaluate(() => {
    const bar = document.querySelector('[data-testid="hud-target"] [role="progressbar"]');
    if (bar === null) return null;
    return { hp: Number(bar.getAttribute("aria-valuenow")), hpMax: Number(bar.getAttribute("aria-valuemax")) };
  });
}

export async function cycleTarget(page: Page): Promise<void> {
  await page.getByTestId("hud-slot-target-cycle").getByRole("button").click();
}

/** 键盘是屏幕方向：2:1 等距投影下屏幕向右是 x − y 增大，屏幕向上是 x + y 增大（与 training.spec.ts 一致）。 */
export function keysToward(from: Pos, to: Pos, deadZone = 1): string[] {
  const dx = to.x - from.x;
  const dy = to.y - from.y;
  const sx = dx - dy;
  const sy = -(dx + dy);
  const keys: string[] = [];
  if (Math.abs(sx) > deadZone) keys.push(sx > 0 ? "KeyD" : "KeyA");
  if (Math.abs(sy) > deadZone) keys.push(sy > 0 ? "KeyS" : "KeyW");
  return keys;
}

export interface WalkOptions {
  readonly arriveM?: number;
  readonly timeoutMs?: number;
  /** 每次转向前回调（可读别的页面、记录采样）；返回 true 就提前停下。 */
  readonly onStep?: (p: Pos) => Promise<boolean>;
}

/** 用 WASD 走到 to 附近；返回走过的位置采样（每次转向一个）。 */
export async function walkTo(page: Page, to: Pos, opts: WalkOptions = {}): Promise<Pos[]> {
  const deadline = Date.now() + (opts.timeoutMs ?? 60_000);
  const trail: Pos[] = [];
  // 营地木栅挡路（P2-D18）：进出营地先经最近的路口。
  for (const via of campWaypoints(await position(page), to)) {
    const leg = await walkStraight(page, via, { ...opts, arriveM: 1.5 }, deadline);
    trail.push(...leg);
    if (leg.stopped) return trail;
  }
  const last = await walkStraight(page, to, opts, deadline);
  trail.push(...last);
  return trail;
}

type Leg = Pos[] & { stopped?: boolean };

/** 不经营地路口、直线（按键转向）走到 to 附近：营地以外的地图（山海城）用，营地路口按 w01 坐标算。 */
export async function walkLine(page: Page, to: Pos, opts: WalkOptions = {}): Promise<Pos[]> {
  return walkStraight(page, to, opts, Date.now() + (opts.timeoutMs ?? 60_000));
}

/** 直线（按键转向）走到 to 附近；onStep 让停下时 stopped 为 true。 */
async function walkStraight(page: Page, to: Pos, opts: WalkOptions, deadline: number): Promise<Leg> {
  const arrive = opts.arriveM ?? 2;
  const trail: Leg = [];
  for (;;) {
    const p = await position(page);
    trail.push(p);
    if (dist(p, to) <= arrive) return trail;
    if ((await opts.onStep?.(p)) === true) {
      trail.stopped = true;
      return trail;
    }
    if (Date.now() > deadline) throw new Error(`没走到 ${to.x}, ${to.y}：停在 ${p.x}, ${p.y}`);
    const keys = keysToward(p, to, Math.min(1, arrive / 2));
    for (const k of keys) await page.keyboard.down(k);
    await page.waitForTimeout(STEER_MS);
    for (const k of keys) await page.keyboard.up(k);
  }
}

/** 按住一组键 ms 毫秒，期间每 100 毫秒采一次位置。 */
export async function holdKeys(page: Page, keys: readonly string[], ms: number): Promise<Pos[]> {
  const trail: Pos[] = [await position(page)];
  for (const k of keys) await page.keyboard.down(k);
  const end = Date.now() + ms;
  while (Date.now() < end) {
    await page.waitForTimeout(SAMPLE_MS);
    trail.push(await position(page));
  }
  for (const k of keys) await page.keyboard.up(k);
  return trail;
}

/** 位置在 ms 毫秒内变化不超过 tol 米即视为站定，返回站定的位置。 */
export async function settle(page: Page, ms = 600, tol = 0.05, timeoutMs = 10_000): Promise<Pos> {
  const deadline = Date.now() + timeoutMs;
  let last = await position(page);
  for (;;) {
    await page.waitForTimeout(ms);
    const now = await position(page);
    if (dist(now, last) <= tol) return now;
    if (Date.now() > deadline) throw new Error(`角色一直在动：${last.x},${last.y} → ${now.x},${now.y}`);
    last = now;
  }
}

/** 倒下时切目标按钮禁用：选目标前先查，立即说明（带最近受伤与身边的怪），不要等到用例超时（2026-12-17 第 12 步倒下后切目标卡到 180 秒超时）。 */
export async function failIfDown(page: Page): Promise<void> {
  if ((await page.getByTestId("hud-self").getAttribute("data-alive")) !== "false") return;
  const at = await position(page);
  throw new Error(`角色已倒下（位置 ${JSON.stringify(at)}）；最近受到的伤害：${await hitsTaken(page)}；身边的怪：${await monstersAround(page, at)}`);
}

/** 切目标直到选中一只敌对怪；accept 可再限定（例如只要已经受伤的那只）。 */
export async function pickHostile(page: Page, accept: (hp: { readonly hp: number; readonly hpMax: number }) => boolean = () => true, tries = 12): Promise<void> {
  await failIfDown(page);
  for (let i = 0; i < tries; i++) {
    await cycleTarget(page);
    await page.waitForTimeout(150);
    const hp = await targetHp(page);
    const hostile = (await page.getByTestId("hud-target").getAttribute("data-relation")) === "hostile";
    if (hp !== null && hostile && accept(hp)) return;
  }
  throw new Error("切了一圈目标也没有选中符合条件的敌对怪");
}

/** 目标框里的距离（米）；没有目标或没显示距离时为 null。 */
export async function targetDistance(page: Page): Promise<number | null> {
  const text = (await page.getByTestId("hud-target").textContent()) ?? "";
  const m = /距离\s*([\d.]+)\s*米/u.exec(text);
  return m === null ? null : Number(m[1]);
}

/** 目标框与调试对象里同一只怪的距离差在这个范围内算对上（两边取样时刻不同）。 */
const SAME_TARGET_M = 2;

/** 切目标直到选中指定的那只怪（目标框不带实体 ID：按生命上限与离自己的距离对上）。 */
export async function pickMonster(page: Page, id: string, tries = 12): Promise<void> {
  await failIfDown(page);
  for (let i = 0; i < tries; i++) {
    const m = await monsterById(page, id);
    if (m === undefined) throw new Error(`要选的怪 ${id} 不在视野里`);
    const hp = await targetHp(page);
    // 没有目标时新 HUD 不渲染目标框，读它的文字会一直等到用例超时：先切一次。
    const d = hp === null ? null : await targetDistance(page);
    if (hp !== null && d !== null && hp.hpMax === m.hpMax && Math.abs(d - dist(m, await position(page))) <= SAME_TARGET_M) return;
    await cycleTarget(page);
    await page.waitForTimeout(150);
  }
  throw new Error(`切了一圈目标也没有选中怪 ${id}`);
}

/** 选中目标后按 Space 普攻，直到目标生命下降。 */
export async function hitTarget(page: Page, timeoutMs = 20_000): Promise<void> {
  const before = await targetHp(page);
  expect(before, "按 Space 前应已选中目标").not.toBeNull();
  await page.keyboard.press("Space");
  await expect.poll(async () => (await targetHp(page))?.hp ?? Number.POSITIVE_INFINITY, { timeout: timeoutMs, message: "目标生命没有下降" }).toBeLessThan(before?.hp ?? 0);
}

/** 画布中心（镜头跟随自己，角色在这里）偏移 (dx, dy) 像素的屏幕点。 */
export async function canvasPoint(page: Page, dx: number, dy: number): Promise<Pos> {
  const box = await page.getByTestId("world-canvas").boundingBox();
  if (box === null) throw new Error("世界画布不可见");
  return { x: box.x + box.width / 2 + dx, y: box.y + box.height / 2 + dy };
}
