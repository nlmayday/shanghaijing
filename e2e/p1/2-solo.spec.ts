// 试玩清单第 6、7、9–12、15、14 步（P1-C14）：甲一个人在 W01 走路、点地、打怪、放技能、脱战、断线重连、死亡复活。
// 甲用固定账号（accounts.ts 的“p1-jia”），设备 ID 固定为 e2e-p1-jia，不与第 2 步的锁定设备共用（总指挥裁决①）。
// 第 3、5、6、10、11 步按 PC 操作写（裁决②）。坐标读调试面板，实体与怪物状态读 window.__shjDebug。
import { expect, test } from "@playwright/test";
import { webBaseURL } from "../tests/targets";
import { castByKey, cooldownLeft, fightUntil, nearestDamagedMonster, waitReady } from "./combat";
import { enterAs, ROLE_JIA, openDevice, type Player } from "./players";
import { CAMP, CAMP_RADIUS_M, CLIFF_APPROACH, CLIFF_INSIDE, cliffEdgeX, GRASS, GRASS_EDGE, GRASS_MONSTERS, GRASS_RADIUS_M, QUIET, RESPAWN, RESPAWN_RADIUS_M, SPAWN, BRUTE } from "./w01";
import { canvasPoint, corrections, debugSelf, netStatus, dist, entities, holdKeys, keysToward, monsterById, pickHostile, position, selfBars, settle, targetHp, walkTo, hitTarget, type Pos } from "./world";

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
/** 灵力自然回复约每秒 1.35 点（后端 2d89202），留足 5 秒等至少回 1 点。 */
const MP_REGEN_WAIT_MS = 5_000;
/** 第 6 步补充：连续走动的时长（A 线复现：每 50 毫秒重发时 20 秒内出现 3–6 米 DRIFT）。 */
const LONG_WALK_MS = 20_000;
/** 第 12 步：站定后怪物离我多走开这么多米才算在回位（不是在追）。 */
const LEASH_AWAY_M = 2;
/** 第 12 步：站定后最多等这么久看怪脱战。 */
const LEASH_WAIT_MS = 15_000;
const DIE_WITHIN_MS = 30_000;

let jia: Player;

test.beforeAll(async ({ browser, request }) => {
  test.setTimeout(180_000);
  jia = await openDevice(browser, "e2e-p1-jia");
  await enterAs(jia, request, ROLE_JIA);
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
  await walkTo(page, { x: CLIFF_APPROACH.x + 5, y: CLIFF_APPROACH.y }, { arriveM: 1.5 });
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
  const mp0 = await castByKey(page, SKILL);
  await expect.poll(async () => (await selfBars(page)).mp, { message: "放技能后灵力应减少" }).toBeLessThan(mp0);
  const cd0 = await cooldownLeft(page, SKILL);
  expect(cd0, "冷却读数").not.toBeNull();
  await page.waitForTimeout(1_100);
  const cd1 = await cooldownLeft(page, SKILL);
  if (cd1 !== null) expect(cd1, "冷却在倒计时").toBeLessThan(cd0 ?? 0);
  // 灵力自然回复（后端 2d89202：变了才发本人的 ResourceSync，约每秒 1.35 点）：按时间等，不按 tick。
  const mpLow = (await selfBars(page)).mp;
  await expect.poll(async () => (await selfBars(page)).mp, { timeout: MP_REGEN_WAIT_MS, message: "灵力应自然回复（几秒内至少回 1 点）" }).toBeGreaterThan(mpLow);

  // Esc 取消当前目标（PC；手机的拖出与取消区到 P9 再验）。
  if ((await targetHp(page)) === null) await pickHostile(page);
  await page.keyboard.press("Escape");
  await expect(page.getByTestId("hud-target")).toHaveClass(/hud-target--empty/u);
});

test("第 12 步 远离到追击距离外：怪停止追击、走回出生位置并回满，回位途中打不动", async () => {
  test.setTimeout(120_000);
  const { page } = jia;
  if ((await nearestDamagedMonster(page)) === undefined) {
    await pickHostile(page);
    await hitTarget(page);
  }
  const m = await nearestDamagedMonster(page);
  if (m === undefined) throw new Error("没有正在打的怪");
  let lowest = m.hp;
  await walkTo(page, QUIET, {
    arriveM: 2,
    onStep: async () => {
      const now = await monsterById(page, m.id);
      if (now === undefined || !now.alive) throw new Error("脱战前怪物离开视野或死了");
      lowest = Math.min(lowest, now.hp);
      return false;
    },
  });
  // 站定后看怪：生命回升，或离我越来越远（往出生点走）才算脱战回位；还在靠近说明仍在追，普攻照样打得动。
  const me = await settle(page);
  const first = await monsterById(page, m.id);
  if (first === undefined) throw new Error("走到空地后怪物离开了视野");
  await expect
    .poll(
      async () => {
        const now = await monsterById(page, m.id);
        return now !== undefined && (now.hp > lowest || dist(now, me) > dist(first, me) + LEASH_AWAY_M);
      },
      { timeout: LEASH_WAIT_MS, message: `站在 ${me.x},${me.y} 等怪脱战：怪应往回走或回血` },
    )
    .toBe(true);
  // 回位途中再普攻：服务端拒绝或不掉血，生命只升不降，直到回满。
  if ((await targetHp(page)) === null) await pickHostile(page, (t) => t.hp < t.hpMax);
  await page.keyboard.press("Space");
  let last = (await monsterById(page, m.id))?.hp ?? 0;
  const deadline = Date.now() + 30_000;
  for (;;) {
    const now = await monsterById(page, m.id);
    if (now === undefined) throw new Error("怪物回位途中离开了视野");
    expect(now.hp, "回位途中生命不降").toBeGreaterThanOrEqual(last);
    last = now.hp;
    if (now.hp === now.hpMax) {
      await page.keyboard.press("Escape");
      expect(dist(now, GRASS), `回满时怪物在 ${now.x},${now.y}，应在草谷刷怪带内`).toBeLessThanOrEqual(GRASS_RADIUS_M + 2);
      break;
    }
    if (Date.now() > deadline) throw new Error(`30 秒内没回满：${now.hp}/${now.hpMax}`);
    await page.waitForTimeout(100);
  }
});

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
