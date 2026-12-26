// 试玩清单第 8、13、16 步（P1-C14）：甲、乙两个浏览器上下文（两台设备）。
// “互相看见”“合力打死同一只怪两端同 tick 收到死亡”都读 window.__shjDebug，不比截图。
// 甲、乙用固定账号（“p1-jia”“p1-yi”，裁决①：不在这里注册）；第 16 步甲换第三个设备 ID 顶号。
import { expect, test } from "@playwright/test";
import { aliveMonstersNear, nearestDamagedMonster } from "./combat";
import { credentialsOf, enterAs, enterFromRoster, loginUI, openDevice, ROLE_JIA, ROLE_YI, type Player } from "./players";
import { webBaseURL } from "../tests/targets";
import { ensureAlive } from "../tests/world-entry";
import { FAR_FROM_QUIET, QUIET, TRAIN } from "./w01";
import { deaths, debugSelf, dist, entities, hitsTaken, hitTarget, monsterById, pickHostile, position, targetHp, walkTo, type Pos } from "./world";

test.use({ baseURL: webBaseURL() });
test.describe.configure({ mode: "serial" });

/** 可见范围（试玩清单第 8 步）：40 米内一定互相看见，超过 44 米一定看不见。 */
const SEE_M = 40;
const UNSEE_M = 44;
/**
 * 距离读的是两端画面上的位置（本地预测在服务端前面一点），视野边上会差几十厘米：
 * 只在离边 1.5 米以内才断言“必须看见”（2026-12-02 开发机 39.8 米处一次没看见）。
 */
const SEE_EDGE_M = 1.5;
/** 刷新 8–12 秒；两端再各放宽一点给检测与网络延迟。 */
const RESPAWN_MIN_S = 8 - 1.5;
const RESPAWN_MAX_S = 12 + 3;
/** 练功点：刷新半径 3 米加回巢半径 8 米（spawn_groups.qingqiu_train_dev）。 */
const TRAIN_BAND_M = 3 + 8;
/** 练功木桩的生命（spawn_groups.yaml training_dummies.hp_max），用来把木桩排除在目标之外。 */
const TRAIN_DUMMY_HP = 100_000;

let jia: Player;
let yi: Player;

test.beforeAll(async ({ browser, request }) => {
  test.setTimeout(240_000);
  jia = await openDevice(browser, "e2e-p1-jia");
  yi = await openDevice(browser, "e2e-p1-yi");
  await enterAs(jia, request, ROLE_JIA);
  await enterAs(yi, request, ROLE_YI);
});

test.afterAll(async () => {
  await jia.context.close();
  await yi.context.close();
});

async function sees(viewer: Player, otherId: string): Promise<boolean> {
  return (await entities(viewer.page)).some((e) => e.kind === "player" && e.id === otherId);
}

test("第 8 步 乙走到甲附近：40 米内互相看见对方角色和名字；乙走远超过 44 米后从甲的画面消失", async () => {
  test.setTimeout(240_000);
  // 上一轮可能停在练功点：进世界时就在狐灵堆里，走出来的路上会被打倒，倒下就复活再走。
  await Promise.all([reachAlive(jia, QUIET), reachAlive(yi, { x: QUIET.x + 3, y: QUIET.y })]);
  const a = await debugSelf(jia.page);
  const b = await debugSelf(yi.page);
  await expect.poll(async () => (await entities(jia.page)).find((e) => e.id === b.id)?.name, { message: "甲应看见乙和乙的名字" }).toBe(b.name);
  await expect.poll(async () => (await entities(yi.page)).find((e) => e.id === a.id)?.name, { message: "乙应看见甲和甲的名字" }).toBe(a.name);

  const jiaAt = await position(jia.page);
  await walkTo(yi.page, FAR_FROM_QUIET, {
    arriveM: 2,
    timeoutMs: 90_000,
    onStep: async (p: Pos) => {
      const d = dist(p, jiaAt);
      // 38.5 米内必须看见、44 米外（同样留 1.5 米边）必须消失；中间的模糊带不断言（总指挥 2026-12-02）。
      if (d <= SEE_M - SEE_EDGE_M) expect(await sees(jia, b.id), `相距 ${d.toFixed(1)} 米时甲应看见乙`).toBe(true);
      if (d > UNSEE_M + SEE_EDGE_M) expect(await sees(jia, b.id), `相距 ${d.toFixed(1)} 米时乙应已从甲的画面消失`).toBe(false);
      return false;
    },
  });
  expect(dist(await position(yi.page), jiaAt), "乙已走到 44 米外").toBeGreaterThan(UNSEE_M);
  await expect.poll(() => sees(jia, b.id), { message: "乙走远后应从甲的画面消失" }).toBe(false);
});

// 用开发练功点（怪少：最多 3 只青丘狐灵加两根木桩，补怪窗口与草谷相同，都是 respawn.normal）：
// 草谷刷怪带怪多，甲在测试中途会被群殴打死（2026-12-01 开发机实测）。木桩生命十万、不会死，只打怪。
const REAL_MONSTER = (t: { hpMax: number }): boolean => t.hpMax < TRAIN_DUMMY_HP;
const REACH_TRIES = 2;
/** 练功点（28,80）北边、营地安全区（圆心 28,28，半径 18）南沿里面的会合点。 */
const TRAIN_STAGING = { x: 28, y: 44 } as const;

/** 走到 to；到了发现已倒下（或途中倒下走不动）就复活再走，最多 REACH_TRIES 次。 */
async function reachAlive(p: Player, to: Pos): Promise<void> {
  const falls: string[] = [];
  for (let i = 0; i < REACH_TRIES; i++) {
    await ensureAlive(p.page);
    const walked = await walkTo(p.page, to, { arriveM: 2, timeoutMs: 120_000 }).then(
      () => true,
      () => false,
    );
    if (walked && (await p.page.getByTestId("hud-self").getAttribute("data-alive")) === "true") return;
    // 倒下：把是谁打的记进报告（试炼凶傀追出刷新点是后端缺陷，路过刷怪带被追打按脚本加固处理）。
    const hits = await hitsTaken(p.page);
    falls.push(hits);
    test.info().annotations.push({ type: "倒下", description: `走向 ${to.x},${to.y} 第 ${i + 1} 次：${hits}` });
  }
  throw new Error(`${REACH_TRIES} 次都没能活着走到 ${to.x}, ${to.y}（途中被打倒）；每次倒下前受到的伤害：${falls.join(" | ")}`);
}

test("第 13 步 甲乙合打同一只怪：两端生命同步下降，两端在同一服务端 tick 收到死亡；8 到 12 秒后同一刷怪带补出新怪", async () => {
  test.setTimeout(300_000);
  // 走到练功点途中会经过刷怪带，可能被打倒（2026-12-02 开发机甲乙都在练功点倒下）：倒下就复活再走一次。
  // 先在营地安全区边上会合，再一起走最后一段、到了马上开打：先到的人在点上干站会被练功点的三只狐灵围殴致死
  // （2026-12-02 开发机连续两轮：甲倒在 55.6,28.8，身边是三只满血 m101，不是试炼凶傀）。
  await Promise.all([reachAlive(jia, TRAIN_STAGING), reachAlive(yi, { x: TRAIN_STAGING.x, y: TRAIN_STAGING.y + 2 })]);
  await Promise.all([reachAlive(jia, TRAIN), reachAlive(yi, { x: TRAIN.x - 2, y: TRAIN.y })]);
  const band = (): Promise<readonly { id: string }[]> => aliveMonstersNear(jia.page, TRAIN, TRAIN_BAND_M);
  const known = new Set((await band()).map((m) => m.id));
  await pickHostile(jia.page, REAL_MONSTER);
  await hitTarget(jia.page);
  const m = await nearestDamagedMonster(jia.page);
  if (m === undefined) throw new Error("甲没打出伤害");

  // 乙选中同一只：已受伤、且生命与调试对象里这只怪一致。
  await pickHostile(yi.page, (t) => REAL_MONSTER(t) && t.hp < t.hpMax);
  const yiView = await monsterById(yi.page, m.id);
  expect(yiView, "乙的画面里也有这只怪").toBeDefined();
  expect((await targetHp(yi.page))?.hpMax).toBe(yiView?.hpMax);
  const hpBefore = yiView?.hp ?? 0;
  await yi.page.keyboard.press("Space");
  for (const p of [jia, yi]) {
    await expect.poll(async () => (await monsterById(p.page, m.id))?.hp ?? 0, { message: "两端看到的怪物生命都在下降" }).toBeLessThan(hpBefore);
  }

  const died = async (p: Player): Promise<number | undefined> => (await deaths(p.page)).find((d) => d.id === m.id)?.tick;
  await expect.poll(async () => (await died(jia)) !== undefined && (await died(yi)) !== undefined, { timeout: 90_000, message: "两端都应收到这只怪的死亡" }).toBe(true);
  const diedAt = Date.now();
  expect(await died(yi), "两端收到死亡的服务端 tick 相同").toBe(await died(jia));
  for (const p of [jia, yi]) {
    await expect.poll(async () => (await monsterById(p.page, m.id))?.alive ?? false, { timeout: 3_000, message: "死亡后两端都不再显示这只怪为存活" }).toBe(false);
    await p.page.keyboard.press("Escape");
  }

  const fresh = async (): Promise<boolean> => (await band()).some((x) => !known.has(x.id) && x.id !== m.id);
  await expect.poll(fresh, { timeout: RESPAWN_MAX_S * 1000, intervals: [200], message: "同一刷怪带应补出新怪" }).toBe(true);
  const waited = (Date.now() - diedAt) / 1000;
  expect(waited, `补怪用了 ${waited.toFixed(1)} 秒`).toBeGreaterThanOrEqual(RESPAWN_MIN_S);
  expect(waited).toBeLessThanOrEqual(RESPAWN_MAX_S);
  // 收尾回到营地安全区：不然下一次登录（之后的用例、下一轮）就站在练功点狐灵堆里，进图就被打（2026-12-02 hud-c19 因此失败）。
  await Promise.all([reachAlive(jia, TRAIN_STAGING), reachAlive(yi, { x: TRAIN_STAGING.x, y: TRAIN_STAGING.y + 2 })]);
});

test("第 16 步 甲在另一个浏览器用同一账号登录：看到“旧设备仍在线”确认；确认后旧浏览器提示已在其他设备登录并回登录页，新浏览器进入世界", async ({ browser, request }) => {
  test.setTimeout(120_000);
  const jia2 = await openDevice(browser, "e2e-p1-jia-2");
  try {
    expect(await loginUI(jia2, await credentialsOf(request, ROLE_JIA), { takeover: false }), "同账号在线时应先要求确认顶号").toBe("takeover");
    await expect(jia2.page.getByText("旧设备仍在线")).toBeVisible();
    await jia2.page.getByRole("button", { name: "确认顶号" }).click();
    await expect(jia2.page.locator('[data-screen="UI-ROLE-001"]')).toBeVisible();

    await expect(jia.page.getByText("已在其他设备登录").first()).toBeVisible({ timeout: 15_000 });
    const back = jia.page.getByRole("button", { name: "返回登录" });
    if (await back.isVisible()) await back.click();
    await expect(jia.page.locator('[data-screen="UI-ACC-002"]')).toBeVisible();

    await enterFromRoster(jia2.page);
    await expect(jia2.page.getByTestId("hud-net")).toHaveAttribute("data-level", /ok|weak/);
  } finally {
    await jia2.context.close();
  }
});
