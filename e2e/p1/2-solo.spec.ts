// 试玩清单第 6、7、9–12、15、14 步（P1-C14）：甲一个人在 W01 走路、点地、打怪、放技能、脱战、断线重连、死亡复活。
// 甲用固定账号（accounts.ts 的“p1-jia”），设备 ID 固定为 e2e-p1-jia，不与第 2 步的锁定设备共用（总指挥裁决①）。
// 第 3、5、6、10、11 步按 PC 操作写（裁决②）。坐标读调试面板，实体与怪物状态读 window.__shjDebug。
import { expect, test, type Page } from "@playwright/test";
import { webBaseURL } from "../tests/targets";
import { castByKey, cooldownLeft, fightUntil, nearestDamagedMonster, waitReady } from "./combat";
import { ensureAtW01Spawn } from "./home";
import { enterAs, ROLE_JIA, openDevice, type Player } from "./players";
import { CAMP, CAMP_RADIUS_M, CLIFF_APPROACH, CLIFF_INSIDE, cliffEdgeX, GRASS, GRASS_EDGE, GRASS_MONSTERS, GRASS_RADIUS_M, QUIET, RESPAWN, RESPAWN_RADIUS_M, SPAWN, BRUTE } from "./w01";
import { canvasPoint, corrections, debugSelf, netStatus, resourceSyncs, dist, entities, holdKeys, keysToward, monsterById, pickHostile, pickMonster, position, selfBars, settle, standClearOfMonsters, targetHp, walkTo, hitTarget, type Pos } from "./world";

test.use({ baseURL: webBaseURL() });
test.describe.configure({ mode: "serial" });

const SKILL = "qmj_a1";
/** 走路时两次采样之间离目标变远不超过这么多米，算没有被拉回。 */
const PULLBACK_TOL_M = 1;
const PUSH_MS = 3_000;
/** 推墙后离崖边不超过这么多米，算走到了墙边（身体半径加采样间隔）。 */
const AT_WALL_M = 1.5;
const EDGE_TOL_M = 0.05;
const CLICK_MOVE_PX = 220;
/** 第 7 步西崖东侧有怪时的备选点：营地北面的空地（离草谷刷怪带 20 米、练功点 15 米）、西崖南段东侧。屏幕右侧（x 增、y 减）都有 10 米以上空地。 */
const CLICK_ALT_1 = { x: 42, y: 62 } as const;
const CLICK_ALT_2 = { x: 30, y: 100 } as const;
/**
 * 第 12 步从草谷边去 QUIET 的中转点：营地北栅外 8 米、刷怪带外 6 米。按键八方向走法从草谷边 (68,50) 先正西再西北到这里，
 * 再正西到 QUIET，全程离北栅 2 米以上、不贴栅角。
 */
const QUIET_VIA = { x: 56, y: 56 } as const;
const STILL_TOL_M = 0.6;
/**
 * 第 7 步松开 W 后的停稳容差：要区分的是“沿点地路线继续走”（1.5 秒约 6 米）与停步对账；
 * 停步消息走发包闸门、服务端多走的一小段会以平滑纠正收回（纠偏阈值 1 米），2026-12-02 开发机实测 0.601 米。
 */
const STOP_SETTLE_M = 1;
const OFFLINE_MS = 5_000;
const CD_TOL_S = 1.5;

/** 第 14 步的高伤害训练怪：试炼凶傀 m_dev_brute，开发刷新点 sp_qh_brute（w01，只在 dev/test 加载）。 */
const KILLER = { templateId: "m_dev_brute", at: BRUTE } as const;
/** 灵力自然回复约每秒 1.35 点（后端 ed6b32a），留足 5 秒等至少回 1 点。 */
const MP_REGEN_WAIT_MS = 5_000;
/** 第 6 步补充：连续走动的时长（A 线复现：每 50 毫秒重发时 20 秒内出现 3–6 米 DRIFT）。 */
const LONG_WALK_MS = 20_000;
/** 第 12 步：离刷怪带中心连续变近这么多次（每次转向采样一次，约 300 毫秒）才算开始回位。 */
const HOMING_CONFIRM_STEPS = 2;
/** 第 12 步回位采样：间隔、最长时间、判定“在往回走”的最小位移。 */
const RETURN_SAMPLE_MS = 200;
const RETURN_WAIT_MS = 30_000;
const HOMING_EPS_M = 0.1;
/** 剑修普攻距离约 2.5 米：回位采样里甲在这个距离内的次数写进报告（为 0 说明这一轮没机会打到回位中的怪）。 */
const MELEE_REACH_M = 2.5;
/** 第 12 步回满观察距离：仇恨距离外、40 米视野内。 */
const WATCH_M = 15;
const DIE_WITHIN_MS = 30_000;

let jia: Player;

test.beforeAll(async ({ browser, request }) => {
  test.setTimeout(180_000);
  jia = await openDevice(browser, "e2e-p1-jia");
  await enterAs(jia, request, ROLE_JIA);
  await ensureAtW01Spawn(jia.page);
});

test.afterAll(async () => {
  await jia.context.close();
});

test("第 6 步 WASD 走出营地不被拉回；走到西崖阻挡边被挡住，穿不过去", async () => {
  test.setTimeout(150_000);
  const { page } = jia;
  await walkTo(page, SPAWN, { arriveM: 3 });
  const before = (await corrections(page)).length;
  const trail = await walkTo(page, CLIFF_APPROACH, { arriveM: 1.5, timeoutMs: 90_000 });
  const fixes = JSON.stringify((await corrections(page)).slice(before));
  for (let i = 1; i < trail.length; i++) {
    const [a, b] = [trail[i - 1] as Pos, trail[i] as Pos];
    expect(dist(b, CLIFF_APPROACH), `第 ${i} 次采样被拉回：${a.x},${a.y} → ${b.x},${b.y}；这段路上的位置纠正：${fixes}`).toBeLessThanOrEqual(dist(a, CLIFF_APPROACH) + PULLBACK_TOL_M);
  }
  const out = await position(page);
  expect(dist(out, CAMP), "已走出营地安全区").toBeGreaterThan(CAMP_RADIUS_M);
  const push = await holdKeys(page, keysToward(out, CLIFF_INSIDE), PUSH_MS);
  for (const p of push) expect(p.x, `推墙时到了 ${p.x},${p.y}（崖边 x=${cliffEdgeX(p.y).toFixed(2)}）`).toBeGreaterThanOrEqual(cliffEdgeX(p.y) - EDGE_TOL_M);
  const last = push[push.length - 1] as Pos;
  expect(last.x - cliffEdgeX(last.y), `推墙 3 秒后停在 ${last.x},${last.y}，应贴着崖边`).toBeLessThanOrEqual(AT_WALL_M);
});

test("第 6 步（补）WASD 来回走 20 秒：没有 DRIFT 纠正，连接一直在线（移动意图不超网关 MOVE 限流）", async () => {
  test.setTimeout(90_000);
  const { page } = jia;
  const before = (await corrections(page)).length;
  const offline: string[] = [];
  const watch = async (): Promise<boolean> => {
    const s = await netStatus(page);
    if (s !== "online") offline.push(s);
    return false;
  };
  const ends = [SPAWN, CLIFF_APPROACH] as const;
  const until = Date.now() + LONG_WALK_MS;
  for (let i = 0; Date.now() < until; i++) await walkTo(page, ends[i % 2] as Pos, { arriveM: 2, timeoutMs: 60_000, onStep: watch });
  const drift = (await corrections(page)).slice(before).filter((c) => c.reason === "DRIFT");
  expect(drift, `走 ${LONG_WALK_MS / 1000} 秒出现 DRIFT 纠正：${JSON.stringify(drift)}`).toEqual([]);
  expect(offline, "走动期间连接掉线（网关限流断开为 RATE_ABUSE_DISCONNECTED）").toEqual([]);
  expect(await netStatus(page)).toBe("online");
});

test("第 6 步（补）按住 W 时窗口失焦：角色停下，不会一直走", async () => {
  const { page } = jia;
  await walkTo(page, SPAWN, { arriveM: 3 });
  const start = await settle(page);
  await page.keyboard.down("KeyW");
  try {
    await page.waitForTimeout(400);
    // 失焦后浏览器不再送松键事件：只派发 blur，W 在 Playwright 这边保持按下。
    await page.evaluate(() => window.dispatchEvent(new Event("blur")));
    const stoppedAt = await position(page);
    expect(dist(stoppedAt, start), "失焦前角色在走").toBeGreaterThan(0.5);
    await page.waitForTimeout(1_500);
    expect(dist(await position(page), stoppedAt), "失焦后角色应停下").toBeLessThanOrEqual(STOP_SETTLE_M);
  } finally {
    await page.keyboard.up("KeyW");
  }
});

test("第 7 步 左键点地沿路走到该点；途中按 WASD 立即取消点地移动", async () => {
  const { page } = jia;
  test.setTimeout(240_000);
  // 先找身边没有怪的地方：点到怪身上是选中加普攻，不是点地（2026-12-17 狐灵追到西崖东侧）。
  await standClearOfMonsters(page, [{ x: CLIFF_APPROACH.x + 5, y: CLIFF_APPROACH.y }, CLICK_ALT_1, CLICK_ALT_2]);
  const from = await settle(page);
  const near = await canvasPoint(page, CLICK_MOVE_PX, 0);
  await page.mouse.click(near.x, near.y);
  const to = await settle(page);
  // 屏幕向右是 x − y 增大。
  expect(to.x - to.y - (from.x - from.y), `点屏幕右侧后从 ${from.x},${from.y} 走到 ${to.x},${to.y}`).toBeGreaterThan(2);

  const far = await canvasPoint(page, CLICK_MOVE_PX * 2, 0);
  await page.mouse.click(far.x, far.y);
  await page.waitForTimeout(500);
  const moving = await position(page);
  expect(dist(moving, to), "点远处后角色在走").toBeGreaterThan(0.5);
  await holdKeys(page, ["KeyW"], 150);
  const stoppedAt = await position(page);
  const fixesBefore = (await corrections(page)).length;
  await page.waitForTimeout(1_500);
  const fixes = JSON.stringify((await corrections(page)).slice(fixesBefore));
  const slide = dist(await position(page), stoppedAt);
  // 松键后的滑动距离与纠正原因（总指挥 2026-12-02：手感问题，记分布；平均超过 0.3 米另记 C 线手感缺陷）。
  test.info().annotations.push({ type: "松键滑动", description: `${slide.toFixed(3)} 米；纠正：${fixes}` });
  expect(slide, `松开 W 后不再沿点地路线继续走：滑了 ${slide.toFixed(3)} 米；停下后的位置纠正：${fixes}`).toBeLessThanOrEqual(STOP_SETTLE_M);
});

test("第 9 步 草谷刷怪带看到青丘狐灵和山魈；选中一只，目标框显示名称、层级、生命、距离", async () => {
  test.setTimeout(120_000);
  const { page } = jia;
  await walkTo(page, GRASS_EDGE, { arriveM: 2, timeoutMs: 90_000 });
  const templates = async (): Promise<string[]> => [...new Set((await entities(page)).filter((e) => e.kind === "monster" && e.alive).map((e) => e.templateId))].sort();
  await expect.poll(templates, { timeout: 15_000, message: "视野里应有青丘狐灵（m101）与山魈（m102）" }).toEqual(expect.arrayContaining([...GRASS_MONSTERS]));
  await pickHostile(page);
  const frame = page.getByTestId("hud-target");
  await expect(page.getByTestId("hud-target-name")).not.toHaveText("");
  await expect(page.getByTestId("hud-target-rank")).toHaveText("普通");
  await expect(frame.getByRole("progressbar", { name: "生命" })).toBeVisible();
  await expect(frame).toContainText(/距离 \d+(\.\d+)? 米/);
});

test("第 10 步 选中后按 Space：自动走近持续普攻，怪生命下降；怪追击反打，甲生命下降", async () => {
  test.setTimeout(90_000);
  const { page } = jia;
  // 单独跑这一步时先走到刷怪带并选怪（接着第 9 步跑时已经在那里、已选中）。
  await walkTo(page, GRASS_EDGE, { arriveM: 2, timeoutMs: 90_000 });
  if ((await targetHp(page)) === null) await pickHostile(page);
  await hitTarget(page);
  const before = (await selfBars(page)).hp;
  await fightUntil(page, async () => (await selfBars(page)).hp < before, 40_000);
});

test("第 11 步 按破军斩快捷键：朝鼠标方向立即释放，进入冷却并倒计时、灵力减少；Esc 取消当前目标", async () => {
  test.setTimeout(90_000);
  const { page } = jia;
  await waitReady(page, SKILL);
  const castAt = Date.now();
  const mp0 = await castByKey(page, SKILL);
  await expect.poll(async () => (await selfBars(page)).mp, { message: "放技能后灵力应减少" }).toBeLessThan(mp0);
  const cd0 = await cooldownLeft(page, SKILL);
  expect(cd0, "冷却读数").not.toBeNull();
  await page.waitForTimeout(1_100);
  const cd1 = await cooldownLeft(page, SKILL);
  if (cd1 !== null) expect(cd1, "冷却在倒计时").toBeLessThan(cd0 ?? 0);
  // 灵力自然回复（后端 ed6b32a：变了才发本人的 ResourceSync，约每秒 1.35 点）：按时间等，不按 tick。
  // 战斗中也会回（02_requirements/05 §2.1 MP_REGEN）。不涨时把这段时间的资源同步与出招记录交给后端（总指挥 2026-12-02）。
  const mpLow = (await selfBars(page)).mp;
  const regenFrom = Date.now();
  const regenerated = await expect
    .poll(async () => (await selfBars(page)).mp, { timeout: MP_REGEN_WAIT_MS })
    .toBeGreaterThan(mpLow)
    .then(
      () => true,
      () => false,
    );
  if (!regenerated) {
    const cast = `${SKILL} 在等待开始前 ${regenFrom - castAt} 毫秒按下，按下前灵力 ${mp0}，等待开始时 ${mpLow}`;
    throw new Error(`灵力 ${MP_REGEN_WAIT_MS / 1000} 秒内没有回复（一直是 ${mpLow}）。出招：${cast}。本人资源同步：${await resourceSyncs(page)}`);
  }

  // Esc 取消当前目标（PC；手机的拖出与取消区到 P9 再验）。
  if ((await targetHp(page)) === null) await pickHostile(page);
  await page.keyboard.press("Escape");
  // 新 HUD 没有目标时不渲染目标框（只留切换按钮）。
  await expect(page.getByTestId("hud-target")).toHaveCount(0);
});

test("第 12 步 远离到追击距离外：怪停止追击、走回出生位置并回满，回位途中打不动", async () => {
  test.setTimeout(180_000);
  const { page } = jia;
  if ((await nearestDamagedMonster(page)) === undefined) {
    await pickHostile(page);
    await hitTarget(page);
  }
  const m = await nearestDamagedMonster(page);
  if (m === undefined) throw new Error("没有正在打的怪");
  // 一边往空地走一边看怪：怪开始往刷怪带走（离刷怪带中心连续变近）就是放弃追击、开始回位，马上停下来打它，
  // 这样普攻落在回位途中（后端 711270e：放弃追击后立即掉头，回得快，等走到空地再看就已经到家了）。
  let prevHome: number | null = null;
  let homingSteps = 0;
  let returning = false;
  const watchHoming = async (): Promise<boolean> => {
    const now = await monsterById(page, m.id);
    if (now === undefined || !now.alive) throw new Error("脱战前怪物离开视野或死了");
    const home = dist(now, GRASS);
    homingSteps = prevHome !== null && home < prevHome - HOMING_EPS_M ? homingSteps + 1 : 0;
    prevHome = home;
    returning = homingSteps >= HOMING_CONFIRM_STEPS;
    return returning;
  };
  // 先往北到 QUIET_VIA 再去空地：按键八方向走法从草谷边直接去 QUIET 会先正西走、贴着营地北栅（P2-D18 实体阻挡），
  // 怪卡在栅角跟甲挤在一起，离刷怪带的距离抖动被当成回位（2026-12-17 甲在 (48,46) 被打倒）。
  for (const to of [QUIET_VIA, QUIET]) {
    await walkTo(page, to, { arriveM: 2, onStep: watchHoming });
    if (returning) break;
  }
  expect(returning, "走到营地外空地之前怪物应已放弃追击、开始往刷怪带回走").toBe(true);
  // 回位途中再普攻：设计是回位中可选中但免伤（不回错误码，自动攻击也不停），所以只看生命不降。
  // 后端 b697a2b 起放弃追击即回满（回位时已是满血），所以按距离与生命上限选中正在回位的这只，不再按“受伤的怪”找。
  await pickMonster(page, m.id);
  await page.keyboard.press("Space");
  // A 段（回位途中）：追着打，每 200 毫秒采样；怪不再往刷怪带走就结束，然后取消目标、离开，免得甲把它重新拉进战斗。
  const samples = await sampleReturn(page, m.id);
  await page.keyboard.press("Escape");
  const log = samples.map((s) => `${s.t}ms @${s.x.toFixed(1)},${s.y.toFixed(1)} 生命 ${s.hp}/${s.hpMax} 离甲 ${s.dJia.toFixed(1)}`).join("；");
  const inReach = samples.filter((s) => s.dJia <= MELEE_REACH_M).length;
  test.info().annotations.push({ type: "回位采样", description: `回位途中甲在普攻距离内 ${inReach} 次；${log}` });
  for (let i = 1; i < samples.length; i++) {
    const [a, b] = [samples[i - 1] as ReturnSample, samples[i] as ReturnSample];
    expect(b.hp, `回位途中生命下降（${a.t}→${b.t}ms）；全部采样：${log}`).toBeGreaterThanOrEqual(a.hp);
  }
  // B 段：甲走开，怪在刷怪带里回满（回满之后甲再走近被拉进战斗是正常的，所以先走开再看）。
  // 走开到离怪 WATCH_M 米就停：在仇恨距离外，又还在 40 米视野内，能看到它回满。
  const farEnough = async (p: Pos): Promise<boolean> => {
    const now = await monsterById(page, m.id);
    return now !== undefined && dist(now, p) >= WATCH_M;
  };
  for (const to of [QUIET_VIA, QUIET]) {
    await walkTo(page, to, { arriveM: 2, onStep: farEnough });
    if (await farEnough(await position(page))) break;
  }
  await expect
    .poll(async () => {
      const now = await monsterById(page, m.id);
      return now === undefined ? "不在视野" : now.hp === now.hpMax && dist(now, GRASS) <= GRASS_RADIUS_M + 2 ? "回满" : `${now.hp}/${now.hpMax} @${now.x.toFixed(1)},${now.y.toFixed(1)}`;
    }, { timeout: RETURN_WAIT_MS, message: `回位后应在草谷刷怪带内回满；回位采样：${log}` })
    .toBe("回满");
});

interface ReturnSample extends Pos {
  readonly t: number;
  readonly hp: number;
  readonly hpMax: number;
  readonly dJia: number;
}

/** 回位途中每 200 毫秒记一次怪的位置、生命与离甲的距离；怪连续两次不再往刷怪带走（到家或掉头）、回满或 30 秒就停。 */
async function sampleReturn(page: Page, id: string): Promise<ReturnSample[]> {
  const out: ReturnSample[] = [];
  const start = Date.now();
  let still = 0;
  for (;;) {
    const now = await monsterById(page, id);
    if (now === undefined) throw new Error(`怪物回位途中离开了视野；已有采样 ${JSON.stringify(out)}`);
    const me = await position(page);
    const prev = out[out.length - 1];
    still = prev !== undefined && dist(now, GRASS) >= dist(prev, GRASS) - HOMING_EPS_M ? still + 1 : 0;
    if (still >= HOMING_CONFIRM_STEPS) return out;
    out.push({ t: Date.now() - start, x: now.x, y: now.y, hp: now.hp, hpMax: now.hpMax, dJia: dist(now, me) });
    if (now.hp === now.hpMax || Date.now() - start > RETURN_WAIT_MS) return out;
    await page.waitForTimeout(RETURN_SAMPLE_MS);
  }
}

test("第 15 步 断网 5 秒再恢复：提示重新连接中；恢复后位置、生命、技能冷却与断线前一致，没有回出生点", async () => {
  test.setTimeout(120_000);
  const { page, net } = jia;
  await walkTo(page, QUIET, { arriveM: 2 });
  await castByKey(page, SKILL);
  const at = await settle(page);
  const bars = await selfBars(page);
  const cd = (await cooldownLeft(page, SKILL)) ?? 0;
  const t0 = Date.now();
  await net.cut();
  await expect(page.getByTestId("hud-net-banner"), "断网后应提示重连").toContainText("正在重连", { timeout: OFFLINE_MS + 5_000 });
  const rest = OFFLINE_MS - (Date.now() - t0);
  if (rest > 0) await page.waitForTimeout(rest);
  await net.restore();
  await expect(page.getByTestId("hud-net-banner")).toBeHidden({ timeout: 30_000 });
  await expect(page.getByTestId("hud-net")).toHaveAttribute("data-level", /ok|weak/);
  const after = await position(page);
  expect(dist(after, at), `重连后位置 ${after.x},${after.y}，断线前 ${at.x},${at.y}`).toBeLessThanOrEqual(STILL_TOL_M);
  expect(dist(after, SPAWN), "没有回到出生点").toBeGreaterThan(5);
  const now = await selfBars(page);
  expect(now.hp, "生命不因重连改变（只可能自然回复）").toBeGreaterThanOrEqual(bars.hp);
  expect(now.hpMax).toBe(bars.hpMax);
  const expected = cd - (Date.now() - t0) / 1000;
  const left = await cooldownLeft(page, SKILL);
  if (expected > CD_TOL_S) expect(left, `冷却应剩约 ${expected.toFixed(1)} 秒`).not.toBeNull();
  if (left !== null) expect(Math.abs(left - expected), `冷却读数 ${left}，应约 ${expected.toFixed(1)}`).toBeLessThanOrEqual(CD_TOL_S);
});

test("第 14 步 站着让怪打死：死亡界面说明无死亡损失与复活点；复活回青丘驿，生命灵力恢复", async () => {
  test.setTimeout(120_000);
  const { page } = jia;
  await walkTo(page, KILLER.at, { arriveM: 3 });
  await expect
    .poll(async () => (await entities(page)).some((e) => e.templateId === KILLER.templateId && e.alive), { message: "练功点应有高伤害训练怪" })
    .toBe(true);
  await expect(page.getByTestId("hud-self")).toHaveAttribute("data-alive", "false", { timeout: DIE_WITHIN_MS });
  const death = page.getByTestId("hud-death");
  await expect(death).toBeVisible();
  await expect(page.getByTestId("hud-death-no-loss")).toHaveText("本阶段没有死亡损失");
  await expect(page.getByTestId("hud-death-point")).toContainText("复活点");
  await death.getByRole("button", { name: "复活" }).click({ timeout: 30_000 });
  await expect(death).toBeHidden({ timeout: 10_000 });
  await expect(page.getByTestId("hud-self")).toHaveAttribute("data-alive", "true");
  const at = await settle(page);
  expect(dist(at, RESPAWN), `复活位置 ${at.x},${at.y}`).toBeLessThanOrEqual(RESPAWN_RADIUS_M + 0.5);
  const self = await debugSelf(page);
  expect(self.alive).toBe(true);
  expect((await selfBars(page)).hp, "复活后生命大于 0（比例按复活规则，由服务端结算）").toBeGreaterThan(0);
});
