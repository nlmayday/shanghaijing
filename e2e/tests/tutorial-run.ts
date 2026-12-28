// 新号自己走完强制教学（总指挥 2026-12-26：用例不依赖共用号的历史状态）。新角色在教学里只放出部分 HUD
// （第 1 步没有小地图、目标框），要完整 HUD 的用例先用这里走完五步。步骤与标记读调试对象 __shjDebug.tutorial()，
// 完成判定在服务端：每步反复做动作，直到服务端换到下一步。
import { expect, test, type APIRequestContext, type Locator, type Page } from "@playwright/test";
import { freshAccount, markPrepared, preparedIn } from "./accounts";
import { ensureAlive, ensureCharacter, enterWorld } from "./world-entry";
import { dist, entities, position, walkTo, type DebugTutorial, type Pos } from "../p1/world";

/** 教学狐灵（tutorial_steps 第 2、4 步的 target_monster_ids）。 */
const TUTORIAL_FOX = "m101_tut";
/** 第 5 步的引路人（tutorial_steps 第 5 步 npc_id）站位：data/maps/w01/map.yaml 的 npc_qh_01_stand。
 * 第 4 步打完狐灵时离他二十多米、不在视野里，先走到站位旁；实体按站位附近的 NPC 认（实体表不带 NPC 编号）。 */
const GUIDE_STAND: Pos = { x: 25, y: 30 };
const STAND_MATCH_M = 2;
/** 走到离怪这么近再点它（普攻会自己追，这里只求在视野里点得准）。 */
const NEAR_FOX_M = 4;
const NEAR_NPC_M = 3;
/** 一步最多做这么久；教学狐灵 ×1.5 血量后光身一只要 9–15 秒（后端 2026-12-26）。 */
const STEP_TIMEOUT_MS = 180_000;
const POLL_MS = 400;
const NO_TUTORIAL_PROBE = "调试对象没有 tutorial()、screenAt()：部署带它们的版本，或设 SHJ_LOCAL_DIST 用本机构建（local-dist.ts）";
/** 进世界后等调试对象与本人出现最多这么久。 */
const PROBE_WAIT_MS = 30_000;
/** 两步之间服务端可能有一两帧不带教学：连续这么久都没有才算走完。 */
const DONE_CONFIRM_MS = 4_000;

/**
 * 教学里两处资产操作的点法（P2-C16 重复点击用例借教学里必定掉落的武器测拾取与穿戴）：不给时照常点一下、双击一下。
 * pick 收到掉落列表里的“拾取”按钮；equip 收到背包格（带 data-item-id）。
 */
export interface TutorialHooks {
  readonly pick?: (button: Locator) => Promise<void>;
  readonly equip?: (cell: Locator) => Promise<void>;
}

let hooks: TutorialHooks = {};

async function tutorial(page: Page): Promise<DebugTutorial | null> {
  return page.evaluate(() => window.__shjDebug?.tutorial?.() ?? null);
}

async function stepId(page: Page): Promise<string | null> {
  return (await tutorial(page))?.stepId ?? null;
}

/** 等教学离开 id 这一步；act 每轮做一次。 */
async function untilLeaves(page: Page, id: string, act: () => Promise<void>): Promise<void> {
  const deadline = Date.now() + STEP_TIMEOUT_MS;
  while ((await stepId(page)) === id) {
    if (Date.now() > deadline) throw new Error(`教学 ${id} 在 ${STEP_TIMEOUT_MS / 1000} 秒内没有完成，停在 ${JSON.stringify(await position(page))}`);
    await ensureAlive(page);
    await page.locator(".ui-window").first().isVisible().then((open) => (open ? page.keyboard.press("Escape") : undefined));
    await act();
    await page.waitForTimeout(POLL_MS);
  }
}

const leftStep = (page: Page, id: string) => async (): Promise<boolean> => (await stepId(page)) !== id;

async function marker(page: Page): Promise<Pos | null> {
  return (await tutorial(page))?.markers[0] ?? null;
}

async function clickWorld(page: Page, at: Pos, button: "left" | "right" = "left"): Promise<void> {
  const p = await page.evaluate(({ x, y }) => window.__shjDebug?.screenAt?.(x, y) ?? null, at);
  if (p === null) throw new Error("调试对象没有 screenAt：本机构建（SHJ_LOCAL_DIST）或部署带它的版本");
  await page.mouse.click(p.x, p.y, { button });
}

/** 第 2、4 步：走到教学狐灵旁，点它（选中并普攻）；skill 时再按技能键（第 4 步要求技能命中）。 */
async function fightFox(page: Page, id: string, skill: boolean): Promise<void> {
  const me = await position(page);
  const fox = (await entities(page)).filter((e) => e.templateId === TUTORIAL_FOX && e.alive).sort((a, b) => dist(a, me) - dist(b, me))[0];
  if (fox === undefined) {
    const m = await marker(page);
    if (m !== null) await walkTo(page, m, { arriveM: 2, onStep: leftStep(page, id) });
    return;
  }
  if (dist(fox, me) > NEAR_FOX_M) {
    await walkTo(page, fox, { arriveM: NEAR_FOX_M - 1, onStep: leftStep(page, id), timeoutMs: 30_000 });
    return;
  }
  await clickWorld(page, fox);
  if (skill) for (const k of ["Digit1", "Digit2", "Digit3"]) await page.keyboard.press(k);
  await page.keyboard.press("Space");
}

const EQUIP_NEAR_MARKER_M = 4;

/** 第 3 步：拾取脚边的门派武器，走到标记处（青丘驿）等脱战，再在背包里双击穿上。 */
async function equipWeapon(page: Page): Promise<void> {
  const pick = page.getByTestId("loot-list").getByRole("button", { name: "拾取" }).first();
  if (await pick.isVisible().catch(() => false)) await (hooks.pick === undefined ? pick.click({ timeout: 5_000 }) : hooks.pick(pick)).catch(() => undefined);
  const m = await marker(page);
  // 标记 lm_qh_yi_rest 在驿站休息台边上，走过去常停在约 3 米处（2026-12-27 实跑两次都停在 3.1 米、一直重走不穿）。
  // 这一步按穿戴成功完成，标记只为回营地脱战；营地安全区半径 18 米，离标记 4 米内就够。
  if (m !== null && dist(m, await position(page)) > EQUIP_NEAR_MARKER_M) {
    await walkTo(page, m, { arriveM: EQUIP_NEAR_MARKER_M - 1, onStep: leftStep(page, "tut_forced_equip") });
    return;
  }
  // 战斗中不能换装（scene_rules equip_change_in_combat）：等战斗标记消失。
  if (await page.getByTestId("hud-combat").isVisible().catch(() => false)) return;
  const grid = page.getByTestId("bag-grid");
  if (!(await grid.isVisible().catch(() => false))) await page.keyboard.press("KeyB");
  await expect(grid).toBeVisible();
  const items = grid.locator('[draggable="true"]');
  for (let i = 0; i < (await items.count()); i += 1) {
    const item = items.nth(i);
    if (hooks.equip === undefined) await item.dblclick();
    else await hooks.equip(item);
    await page.waitForTimeout(800);
    if ((await stepId(page)) !== "tut_forced_equip") break;
  }
  await page.keyboard.press("KeyB");
}

/** 第 5 步：走到引路人旁点他，打开服务菜单即完成。 */
async function talkToGuide(page: Page): Promise<void> {
  if (dist(GUIDE_STAND, await position(page)) > NEAR_NPC_M) {
    await walkTo(page, GUIDE_STAND, { arriveM: NEAR_NPC_M - 1, onStep: leftStep(page, "tut_forced_talk") });
    return;
  }
  const npc = (await entities(page)).find((e) => e.kind !== "monster" && e.kind !== "player" && dist(e, GUIDE_STAND) <= STAND_MATCH_M);
  if (npc === undefined) throw new Error(`站位 ${JSON.stringify(GUIDE_STAND)} 旁没有引路人，停在 ${JSON.stringify(await position(page))}`);
  await clickWorld(page, npc);
  await page.waitForTimeout(1_000);
}

async function playStep(page: Page, id: string): Promise<void> {
  switch (id) {
    case "tut_forced_move":
      return untilLeaves(page, id, async () => {
        const m = await marker(page);
        if (m !== null) await walkTo(page, m, { arriveM: 1.5, onStep: leftStep(page, id) });
      });
    case "tut_forced_kill":
      return untilLeaves(page, id, () => fightFox(page, id, false));
    case "tut_forced_equip":
      return untilLeaves(page, id, () => equipWeapon(page));
    case "tut_forced_skill":
      return untilLeaves(page, id, () => fightFox(page, id, true));
    case "tut_forced_talk":
      return untilLeaves(page, id, () => talkToGuide(page));
    default:
      throw new Error(`没见过的强制教学步骤 ${id}`);
  }
}

/** 在世界里把强制教学走完（可选教学不管）；已经走完的角色直接返回。 */
export async function playTutorial(page: Page, with_: TutorialHooks = {}): Promise<void> {
  hooks = with_;
  try {
    await playSteps(page);
  } finally {
    hooks = {};
  }
}

async function playSteps(page: Page): Promise<void> {
  // 调试对象在世界会话建好后才挂上（HUD 可能先出现）；本人出现时进世界快照已到，教学状态（SelfState.tutorial）随快照来。
  // 不先等就会把“还没挂上”当成“没有教学”，四秒后误判走完（2026-12-26 试跑）。
  await page.waitForFunction(() => window.__shjDebug?.self() != null, undefined, { timeout: PROBE_WAIT_MS, polling: POLL_MS });
  // 旧版本的调试对象没有 tutorial()：读出来是 null，会被当成“没有教学”而跳过。
  if (!(await page.evaluate(() => typeof window.__shjDebug?.tutorial === "function" && typeof window.__shjDebug.screenAt === "function"))) throw new Error(NO_TUTORIAL_PROBE);
  let quietSince = Date.now();
  while (Date.now() - quietSince < DONE_CONFIRM_MS) {
    const t = await tutorial(page);
    if (t === null || !t.stepId.startsWith("tut_forced_")) {
      await page.waitForTimeout(POLL_MS);
      continue;
    }
    await playStep(page, t.stepId);
    quietSince = Date.now();
  }
  // 教学结束会关掉引导层；服务菜单之类的窗口留着会挡住用例的第一步。
  if (await page.locator(".ui-window").first().isVisible().catch(() => false)) await page.keyboard.press("Escape");
}

/** 要完整 HUD、又不该带共用号历史状态的用例共用的用途：每次运行注册一个新号走完教学。 */
export const FRESH_HUD_ROLE = "fresh-hud";

/** 备号（注册、建角、走完五步）额外给用例的时间：教学狐灵 ×1.5 血量后试跑约两分钟，留足余量。 */
// 新号走完教学的预算：五步各有 STEP_TIMEOUT_MS 的上限，总预算按它们的和给，卡住时报的是“第几步没完成”，
// 不是整条用例超时（2026-12-27 装备差值用例两次在第 3 步被 300 秒总预算掐断，前两步打狐灵用了大半）。
const FORCED_STEPS = 5;
const PREPARE_BUDGET_MS = FORCED_STEPS * STEP_TIMEOUT_MS;

/** 本次运行的编号（global-setup.ts）；单独跑某个文件没经过 global setup 时按进程算。 */
const RUN = process.env["SHJ_E2E_RUN"] ?? `pid-${process.pid}`;

/**
 * 进世界，角色是本次运行新注册、已走完强制教学的号：不带共用号以前留下的位置、背包与进度。
 * 本次运行第一次用到这个用途时注册并走教学（约两三分钟），之后直接进。注册按 IP 限次（每小时 10 个），所以按用途共用。
 */
export async function enterFreshWorld(page: Page, request: APIRequestContext, role: string): Promise<void> {
  if (!preparedIn(role, RUN)) {
    test.setTimeout(test.info().timeout + PREPARE_BUDGET_MS);
    await freshAccount(request, role);
    await ensureCharacter(request, role);
    await enterWorld(page, request, role, { openDebug: false });
    await playTutorial(page);
    markPrepared(role, RUN);
    return;
  }
  await enterWorld(page, request, role, { openDebug: false });
}
