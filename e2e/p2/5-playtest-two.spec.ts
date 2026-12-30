// P2-C16 试玩清单里要两台设备的步骤（docs/tasks/P2/README.md“试玩清单”第 6 步）：甲、乙各是一个 e2e 账号（有就沿用，没有才注册），
// 各用一个独立的浏览器上下文（等于两台设备），走完强制教学后到青丘草谷。资产结果读服务端下发的视图（window.__shjAsset）。
import { expect, test, type APIRequestContext, type Browser, type BrowserContext, type Page } from "@playwright/test";
import { LOCAL_DIST_LAUNCH_ARGS, localDistDir, serveLocalDist } from "../tests/local-dist";
import { webBaseURL } from "../tests/targets";
import { playTutorial } from "../tests/tutorial-run";
import { ensureAlive, ensureCharacter, enterWorld } from "../tests/world-entry";
import { fightUntil } from "../p1/combat";
import { position, walkTo, type Pos } from "../p1/world";

test.use({ baseURL: webBaseURL(), viewport: { width: 1920, height: 1080 }, ...(localDistDir() === null ? {} : { launchOptions: { args: [...LOCAL_DIST_LAUNCH_ARGS] } }) });
test.describe.configure({ mode: "serial" });

const ROLE_JIA = "p2-two-jia";
const ROLE_YI = "p2-two-yi";

/** 草谷（p1/w01.ts GRASS 一带，m101、m102 刷新点）；乙站在甲旁边，掉落在两人视野里。 */
const GRASS: Pos = { x: 72, y: 52 };
const YI_BESIDE: Pos = { x: 70, y: 50 };
/** 打到甲有一件自己归属的掉落为止（掉落是概率事件）。 */
const FIGHT_FOR_DROP_MS = 900_000;
/** 每段打到出现掉落或被打倒为止，最多这么久。 */
const FIGHT_LEG_MS = 240_000;
/** loot_profiles ownership.protection_ms 为 10 秒：保护结束最多再等这么久。 */
const PROTECTION_WAIT_MS = 20_000;
/** 乙跑到甲身边最多用多久（保护 10 秒，留出看提示的时间）。 */
const YI_RUN_MS = 6_000;
/** 保护期里有人被打倒时最多换几件掉落。 */
const CLICK_ATTEMPTS = 3;

interface Snapshot { readonly holdings?: readonly { readonly templateId: string; readonly amount: number }[] }
const heldTotal = async (p: Page): Promise<number> =>
  ((await p.evaluate(() => (window as unknown as { __shjAsset: { snapshot(): Snapshot } }).__shjAsset.snapshot())).holdings ?? []).reduce((n, h) => n + h.amount, 0);

let ctxJia: BrowserContext;
let ctxYi: BrowserContext;
let jia: Page;
let yi: Page;

/**
 * 进世界走到 at：账号与角色已有就沿用（重跑不再注册，注册每 IP 每小时 10 个），没有才注册建角；
 * 还在强制教学里就先走完。
 */
async function newPlayer(p: Page, request: APIRequestContext, role: string, at: Pos): Promise<void> {
  await ensureCharacter(request, role);
  await enterWorld(p, request, role, { openDebug: false });
  const step = await p.evaluate(() => window.__shjDebug?.tutorial?.()?.stepId ?? null);
  if (step !== null) await playTutorial(p);
  if (await p.getByTestId("npc-menu").isVisible().catch(() => false)) await p.keyboard.press("Escape");
  // 自动拾取默认开（settings-defaults auto_pickup_enabled）：甲会在保护期里自己捡走，测不到两人同时点；两人都关掉。
  await setAutoPickup(p, false);
  await ensureAlive(p);
  await walkTo(p, at, { arriveM: 2, timeoutMs: 180_000 });
}

/** 设置窗口“操作”页里切自动拾取总开关（账号项，存服务端），关窗（同 p2/1-asset-once）。 */
async function setAutoPickup(p: Page, on: boolean): Promise<void> {
  await p.getByTestId("hud-sys-settings").click();
  await p.getByRole("tab", { name: /操作/u }).click();
  const box = p.locator("[data-setting='auto_pickup_enabled']").getByRole("checkbox");
  if ((await box.isChecked()) !== on) await box.click();
  await expect(box).toBeChecked({ checked: on });
  await p.keyboard.press("Escape");
}

const down = async (p: Page): Promise<boolean> => (await p.getByTestId("hud-self").getAttribute("data-alive")) === "false";

/**
 * 甲打怪，直到出现一件甲自己归属、乙那边显示“保护中”的掉落，返回它的行 testid。
 * 新号在草谷连打会被打倒（2026-12-30 实跑倒下后一直躺着）：倒下就复活回草谷接着打；乙被打倒也复活回原位。
 * 甲发现掉落时保护可能已过了大半，乙那边没赶上“保护中”就换下一件。
 */
async function protectedDropSeenByYi(): Promise<string> {
  const seen = new Set<string>();
  const mine = jia.locator("[data-testid^='loot-row-'][data-owner='self']");
  const fresh = async (): Promise<string | null> => {
    for (const id of await mine.evaluateAll((els) => els.map((e) => e.getAttribute("data-testid") ?? ""))) if (id !== "" && !seen.has(id)) return id;
    return null;
  };
  const deadline = Date.now() + FIGHT_FOR_DROP_MS;
  for (;;) {
    if (Date.now() > deadline) throw new Error(`打了 ${FIGHT_FOR_DROP_MS / 1000} 秒没有等到乙看得到的保护中掉落（看过 ${seen.size} 件）`);
    for (const [p, at] of [[jia, GRASS], [yi, YI_BESIDE]] as const) {
      if (await down(p)) {
        await ensureAlive(p);
        await walkTo(p, at, { arriveM: 2, timeoutMs: 180_000 });
      }
    }
    await fightUntil(jia, async () => (await fresh()) !== null || (await down(jia)), FIGHT_LEG_MS).catch(() => undefined);
    const id = await fresh();
    if (id === null) continue;
    seen.add(id);
    // 拾取列表只列自己周围 3 米内的掉落（loot-config nearbyM）：甲看到掉落时它就在甲身边，乙马上走到甲站的地方。
    await walkTo(yi, await position(jia), { arriveM: 1.5, timeoutMs: YI_RUN_MS }).catch(() => undefined);
    const row = yi.getByTestId(id);
    const ok = await expect(row).toHaveAttribute("data-blocked", "protected", { timeout: 2_000 }).then(() => true, () => false);
    if (ok) {
      await expect(row).toHaveAttribute("data-owner", "other");
      // 行里写“他人归属保护 N 秒”，拾取键的说明是“保护中，N 秒后可拾取”（2026-12-30 实跑）。
      await expect(row).toContainText("归属保护");
      await expect(row).toHaveAttribute("title", /保护中/u);
      return id;
    }
    test.info().annotations.push({ type: "drop-missed", description: `${id}：乙走到甲身边后没看到保护中（可见=${await row.isVisible()}）` });
  }
}

test.beforeAll(async ({ browser }: { browser: Browser }) => {
  ctxJia = await browser.newContext({ baseURL: webBaseURL(), viewport: { width: 1920, height: 1080 } });
  ctxYi = await browser.newContext({ baseURL: webBaseURL(), viewport: { width: 1920, height: 1080 } });
  await serveLocalDist(ctxJia);
  await serveLocalDist(ctxYi);
  jia = await ctxJia.newPage();
  yi = await ctxYi.newPage();
});
test.afterAll(async () => {
  await ctxJia.close();
  await ctxYi.close();
});

/**
 * 等到一件乙看过“保护中”、现已过了保护期、两人都站着的掉落。保护期 10 秒里怪还在打：
 * 有人被打倒（2026-12-30 实跑复活框挡住了拾取键）就换下一件，最多 CLICK_ATTEMPTS 次。
 */
async function readyDrop(): Promise<string> {
  for (let attempt = 1; ; attempt += 1) {
    const rowId = await protectedDropSeenByYi();
    await expect(yi.getByTestId(rowId)).not.toHaveAttribute("data-blocked", "protected", { timeout: PROTECTION_WAIT_MS });
    if (!(await down(jia)) && !(await down(yi))) return rowId;
    test.info().annotations.push({ type: "down-before-pick", description: `${rowId}：第 ${attempt} 次，保护期里有人被打倒` });
    if (attempt >= CLICK_ATTEMPTS) throw new Error(`连续 ${CLICK_ATTEMPTS} 次在保护期里有人被打倒`);
  }
}

test("6 乙点甲的掉落：保护期内提示归属保护中；到期后两人同时拾取，只一人得到，另一人看到已被拾取", async ({ request }) => {
  test.setTimeout(1_800_000);
  await newPlayer(jia, request, ROLE_JIA, GRASS);
  await newPlayer(yi, request, ROLE_YI, YI_BESIDE);
  const rowId = await readyDrop();
  const before = [await heldTotal(jia), await heldTotal(yi)] as const;
  const pick = (p: Page) => p.getByTestId(rowId).getByRole("button", { name: "拾取" }).click({ timeout: 5_000 });
  await Promise.all([pick(jia), pick(yi)]);
  await expect.poll(async () => (await heldTotal(jia)) - before[0] + (await heldTotal(yi)) - before[1], { timeout: 10_000, message: "两人合计应只多出这一件" }).toBeGreaterThan(0);
  const gained = [(await heldTotal(jia)) > before[0], (await heldTotal(yi)) > before[1]];
  expect(gained.filter(Boolean), "只有一人得到").toHaveLength(1);
  const loser = gained[0] ? yi : jia;
  // ASSET_PENDING 时客户端静默退避重试到有确定结果（总指挥 2026-12-31，loot-config.json pendingRetry），最终必须是“已被拾取”，不能停在“处理中”。
  await expect(loser.locator(".hud-loot__notices"), "没抢到的一方最终提示已被拾取").toContainText("已被拾取", { timeout: 20_000 });
  await expect(loser.locator(".hud-loot__notices"), "不能停在处理中").not.toContainText("处理中");
  test.info().annotations.push({ type: "winner", description: gained[0] ? "甲" : "乙" });
});
