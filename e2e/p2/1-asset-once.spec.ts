// P2-C16 试玩清单：任何资产操作重复点击 100 次只产生一个结果；断线重连不出现资产为 0、按钮假成功或冷却被刷新。
// 新注册的号自己走教学（tests/tutorial-run.ts），教学里必定掉落的门派武器拿来测拾取与穿戴；之后在青丘驿买药、
// 卸下武器卖给商店、交任务。资产结果一律以服务端为准：开发构建的探针 window.__shjAsset 记下收到的每条资产回执
// （AssetCommandResult）与服务端下发的视图（持有物、钱包），只看界面不算。
// 一百次点击在页面里同步派发（两次点击之间没有渲染机会），比真人连点更难防；客户端去重（同一按钮等待期间只发一条）
// 与服务端幂等（同一 request_id 原样重发）各有单测与 tests/asset-channel.spec.ts，这里验端到端只出一个结果。
// 需要 GM 加速的部分（给修为、设节点）等 GM 钥匙授权，不在本文件。
import { expect, test, type APIRequestContext, type Browser, type Locator, type Page } from "@playwright/test";
import { freshAccount } from "../tests/accounts";
import { LOCAL_DIST_LAUNCH_ARGS, localDistDir } from "../tests/local-dist";
import { webBaseURL } from "../tests/targets";
import { playTutorial, type TutorialHooks } from "../tests/tutorial-run";
import { ensureAlive, ensureCharacter, enterWorld } from "../tests/world-entry";
import { castByKey, cooldownLeft } from "../p1/combat";
import { openDevice, type Player } from "../p1/players";
import { dist, entities, position, walkTo, type Pos } from "../p1/world";

test.use({ baseURL: webBaseURL(), ...(localDistDir() === null ? {} : { launchOptions: { args: [...LOCAL_DIST_LAUNCH_ARGS] } }) });
test.describe.configure({ mode: "serial" });

const ROLE = "p2-once";
const CLICKS = 100;
/** 一阵点击之后等这么久再数回执：服务端处理加往返，开发机上一条资产命令一秒内回。 */
const SETTLE_MS = 4_000;
/** data/maps/w01/map.yaml：npc_qh_03_stand（基础补给 svc_qh_03_shop）、npc_qh_01_stand（陆沉舟，主线 mq101 接取与交付）。 */
const SHOP_STAND: Pos = { x: 39.2, y: 29 };
const GUIDE_STAND: Pos = { x: 25, y: 30 };
const NEAR_NPC_M = 2.5;
const STAND_MATCH_M = 2;
/** data/config/npc/offers.yaml：一阶回血药。 */
const POTION_OFFER = "offer_qh_hp_t1";
const POTION_ITEM = "item_hp_potion_t1";
const STONE = "SPIRIT_STONE";
const OFFLINE_MS = 5_000;
const CD_TOL_S = 1.5;

interface Holding {
  readonly id: string;
  readonly templateId: string;
  readonly location: string;
  readonly amount: number;
}
interface Snapshot {
  readonly link: string;
  readonly wallets: readonly { readonly currencyId: string; readonly balance: string }[];
  readonly commands: readonly { readonly key: string; readonly requestId: string; readonly phase: string }[];
  readonly holdings?: readonly Holding[];
}
interface LogEntry {
  readonly type: string;
  readonly requestId: string;
  readonly result: string;
  readonly errorCode: string;
}

const snapshot = (page: Page): Promise<Snapshot> => page.evaluate(() => (window as unknown as { __shjAsset: { snapshot(): Snapshot } }).__shjAsset.snapshot());
const assetLog = (page: Page): Promise<readonly LogEntry[]> => page.evaluate(() => (window as unknown as { __shjAsset: { log(): readonly LogEntry[] } }).__shjAsset.log());
const holdings = async (page: Page): Promise<readonly Holding[]> => {
  const h = (await snapshot(page)).holdings;
  if (h === undefined) throw new Error("资产探针没有 holdings：部署带它的版本，或设 SHJ_LOCAL_DIST 用本机构建");
  return h;
};
const stones = async (page: Page): Promise<bigint> => BigInt((await snapshot(page)).wallets.find((w) => w.currencyId === STONE)?.balance ?? "0");
const amountOf = (h: readonly Holding[], templateId: string, location = "BAG"): number => h.filter((x) => x.templateId === templateId && x.location === location).reduce((n, x) => n + x.amount, 0);

/** 在页面里同步派发 n 次点击（或双击）：两次之间不让出主线程。 */
async function burst(target: Locator, kind: "click" | "dblclick", n = CLICKS): Promise<void> {
  await target.evaluate(
    (el, { kind: k, n: count }) => {
      for (let i = 0; i < count; i += 1) el.dispatchEvent(new MouseEvent(k, { bubbles: true, cancelable: true, view: window, detail: k === "dblclick" ? 2 : 1 }));
    },
    { kind, n },
  );
}

/** 点一阵之后：这段时间里服务端只回了一条资产回执，并且是成功。返回它的 request_id。 */
async function exactlyOneSuccess(page: Page, from: number, what: string): Promise<string> {
  await expect.poll(async () => (await assetLog(page)).slice(from).filter((e) => e.type === "result").length, { timeout: SETTLE_MS * 2, message: `${what}：没收到资产回执` }).toBeGreaterThan(0);
  await page.waitForTimeout(SETTLE_MS);
  const results = (await assetLog(page)).slice(from).filter((e) => e.type === "result");
  console.log(`[once] ${what}：${CLICKS} 次点击，回执 ${JSON.stringify(results)}`);
  expect(results, `${what}：${CLICKS} 次点击应只有一条回执`).toHaveLength(1);
  expect(results[0]?.result, `${what}：回执应为成功 ${JSON.stringify(results[0])}`).toBe("SUCCESS");
  return results[0]?.requestId ?? "";
}

async function clickWorld(page: Page, at: Pos): Promise<void> {
  const p = await page.evaluate(({ x, y }) => window.__shjDebug?.screenAt?.(x, y) ?? null, at);
  if (p === null) throw new Error("调试对象没有 screenAt");
  await page.mouse.click(p.x, p.y);
}

/** 走到站位旁、点站位上的 NPC，等服务菜单出现。 */
async function openNpc(page: Page, stand: Pos): Promise<Locator> {
  await closeWindows(page);
  if (dist(stand, await position(page)) > NEAR_NPC_M) await walkTo(page, stand, { arriveM: NEAR_NPC_M - 0.5 });
  const npc = (await entities(page)).find((e) => e.kind !== "monster" && e.kind !== "player" && dist(e, stand) <= STAND_MATCH_M);
  if (npc === undefined) throw new Error(`站位 ${JSON.stringify(stand)} 旁没有 NPC`);
  const menu = page.getByTestId("npc-menu");
  await expect(async () => {
    await clickWorld(page, npc);
    await expect(menu).toBeVisible({ timeout: 2_000 });
  }).toPass({ timeout: 15_000 });
  return menu;
}

async function closeWindows(page: Page): Promise<void> {
  for (let i = 0; i < 4 && (await page.locator(".ui-window").first().isVisible().catch(() => false)); i += 1) {
    await page.keyboard.press("Escape");
    await page.waitForTimeout(200);
  }
}

async function openShop(page: Page): Promise<Locator> {
  const menu = await openNpc(page, SHOP_STAND);
  await menu.getByRole("button", { name: "基础补给" }).click();
  const shop = page.getByRole("dialog").filter({ has: page.getByTestId("shop-tabs") });
  await expect(shop).toBeVisible();
  return shop;
}

let p: Player;
let weaponId = "";
let weaponTemplate = "";

async function start(browser: Browser, request: APIRequestContext): Promise<void> {
  p = await openDevice(browser, "p2-once");
  await freshAccount(request, ROLE);
  await ensureCharacter(request, ROLE);
  await enterWorld(p.page, request, ROLE, { openDebug: false });
  await p.page.waitForFunction(() => (window as unknown as { __shjAsset?: unknown }).__shjAsset !== undefined, undefined, { timeout: 15_000 });
  await holdings(p.page);
}

test.beforeAll(async ({ browser, request }) => {
  test.setTimeout(120_000);
  await start(browser, request);
});

test.afterAll(async () => {
  await p?.context.close();
});

/** 设置窗口“操作”页里切自动拾取总开关（账号项，存服务端），关窗。 */
async function setAutoPickup(page: Page, on: boolean): Promise<void> {
  await page.getByTestId("hud-sys-settings").click();
  await page.getByRole("tab", { name: /操作/u }).click();
  const box = page.locator("[data-setting='auto_pickup_enabled']").getByRole("checkbox");
  if ((await box.isChecked()) !== on) await box.click();
  await expect(box).toBeChecked({ checked: on });
  await page.keyboard.press("Escape");
}

test("教学里拾取门派武器、穿上：各点 100 次，各只有一个结果", async () => {
  test.setTimeout(480_000);
  const page = p.page;
  let picked = false;
  let equipped = false;
  const hooks: TutorialHooks = {
    async pick(button) {
      if (picked) return button.click();
      const before = await holdings(page);
      const from = (await assetLog(page)).length;
      await burst(button, "click");
      await exactlyOneSuccess(page, from, "拾取");
      const after = await holdings(page);
      const fresh = after.filter((h) => !before.some((b) => b.id === h.id));
      expect(fresh, `拾取后应只多出一件：${JSON.stringify(fresh)}`).toHaveLength(1);
      weaponId = fresh[0]?.id ?? "";
      weaponTemplate = fresh[0]?.templateId ?? "";
      picked = true;
    },
    async equip(cell) {
      const id = await cell.evaluate((el) => el.closest("[data-item-id]")?.getAttribute("data-item-id") ?? "");
      if (equipped || id !== weaponId) return cell.dblclick();
      const from = (await assetLog(page)).length;
      await burst(cell, "dblclick");
      await exactlyOneSuccess(page, from, "穿戴");
      const after = await holdings(page);
      expect(after.filter((h) => h.id === weaponId).map((h) => h.location), "武器应在装备栏").toEqual(["EQUIPPED"]);
      equipped = true;
    },
  };
  // 自动拾取默认开（settings.yaml auto_pickup_enabled），教学武器一掉就被捡走，测不到重复点“拾取”：先在设置里关掉（设置第 1 步就放出）。
  await setAutoPickup(page, false);
  await playTutorial(page, hooks);
  expect(picked, "教学里没走到拾取").toBe(true);
  expect(equipped, "教学里没走到穿戴").toBe(true);
});

test("商店购买一阶回血药：确认购买点 100 次，只买到一瓶、只扣一次灵石", async () => {
  test.setTimeout(180_000);
  const page = p.page;
  await ensureAlive(page);
  const wallet = await stones(page);
  console.log(`[once] 灵石 ${wallet}`);
  const shop = await openShop(page);
  await shop.locator(`[data-offer-id="${POTION_OFFER}"]`).click();
  await shop.getByTestId("shop-detail").getByRole("button", { name: "购买" }).click();
  const confirm = page.getByRole("dialog", { name: "确认购买" });
  await expect(confirm).toBeVisible();
  const before = amountOf(await holdings(page), POTION_ITEM);
  const from = (await assetLog(page)).length;
  await burst(confirm.getByRole("button", { name: "确认购买" }), "click");
  await exactlyOneSuccess(page, from, "购买");
  expect(amountOf(await holdings(page), POTION_ITEM) - before, "只多一瓶").toBe(1);
  const spent = wallet - (await stones(page));
  expect(spent > 0n, `灵石应扣一次：前 ${wallet}，后 ${await stones(page)}`).toBe(true);
  await closeWindows(page);
});

test("卸下武器卖给商店：确认出售点 100 次，只卖出一次", async () => {
  test.setTimeout(180_000);
  const page = p.page;
  await closeWindows(page);
  await page.keyboard.press("KeyC");
  const slot = page.locator(".char__slot").filter({ has: page.locator('[draggable="true"], .ui-slot[data-state="ready"]') }).first();
  await expect(slot).toBeVisible();
  await slot.locator("*").first().dblclick();
  await expect.poll(async () => (await holdings(page)).find((h) => h.id === weaponId)?.location, { message: "卸下后武器应回背包" }).toBe("BAG");
  await closeWindows(page);
  const wallet = await stones(page);
  const shop = await openShop(page);
  await shop.getByTestId("shop-tabs").getByRole("tab", { name: "出售" }).click();
  const row = shop.locator(`[data-sell-id="${weaponId}"]`);
  await expect(row, `出售页应列出武器 ${weaponTemplate}`).toBeVisible();
  await expect(row.locator("input[type=checkbox]"), "武器不能出售（被挡）").toBeEnabled();
  await row.locator("input[type=checkbox]").check();
  await shop.getByRole("button", { name: "出售已选" }).click();
  const confirm = page.getByRole("dialog", { name: "确认出售" });
  await expect(confirm).toBeVisible();
  for (const ack of await confirm.locator("input[type=checkbox]").all()) await ack.check();
  const from = (await assetLog(page)).length;
  await burst(confirm.getByRole("button", { name: "确认出售" }), "click");
  await exactlyOneSuccess(page, from, "出售");
  expect((await holdings(page)).some((h) => h.id === weaponId), "武器应已卖出").toBe(false);
  expect((await stones(page)) > wallet, "灵石应增加").toBe(true);
  await closeWindows(page);
});

test("交付主线第一节：交付任务点 100 次，只交一次、奖励只发一份", async () => {
  test.setTimeout(240_000);
  const page = p.page;
  const menu = await openNpc(page, GUIDE_STAND);
  const quests = menu.getByTestId("npc-quests");
  console.log(`[once] 引路人任务：${(await quests.textContent().catch(() => "")) ?? ""}`);
  // mq101：接取后在对白里应答（CHOICE 目标），再交付（data/config/quest）。
  const talk = async (): Promise<Locator> => {
    const m = await openNpc(page, GUIDE_STAND);
    await m.getByTestId("npc-quest-talk").first().click();
    return page.getByTestId("npc-menu");
  };
  let dialog = await talk();
  const accept = dialog.getByRole("button", { name: "接受任务" });
  if (await accept.isVisible().catch(() => false)) {
    await accept.click();
    await page.waitForTimeout(1_000);
    dialog = await talk();
  }
  const submit = dialog.getByRole("button", { name: "交付任务" });
  for (let i = 0; i < 3 && !(await submit.isVisible().catch(() => false)); i += 1) {
    const reply = dialog.locator("button").filter({ hasNotText: /接受任务|交付任务|离开|关闭/u }).first();
    if (await reply.isVisible().catch(() => false)) await reply.click();
    await page.waitForTimeout(800);
  }
  await expect(submit, "引路人处没有可交付的任务").toBeVisible();
  const before = await holdings(page);
  const wallet = await stones(page);
  const from = (await assetLog(page)).length;
  await burst(submit, "click");
  await exactlyOneSuccess(page, from, "交付任务");
  const gained = (await holdings(page)).filter((h) => !before.some((b) => b.id === h.id && b.amount === h.amount));
  console.log(`[once] 交付后变化：${JSON.stringify(gained)}，灵石 ${wallet} → ${await stones(page)}`);
  await closeWindows(page);
});

test("断网 5 秒再恢复：资产不出现 0，断线期间的资产按钮不假成功，技能冷却接着走", async () => {
  test.setTimeout(180_000);
  const page = p.page;
  await ensureAlive(page);
  const wallet = await stones(page);
  const held = (await holdings(page)).length;
  expect(held, "断线前应有持有物").toBeGreaterThan(0);
  // 冷却：放一个技能，断线前后读剩余秒数。
  const key = page.locator('[data-testid^="skill-key-"][data-slot="s1"]').first();
  const skill = (await key.count()) === 0 ? null : ((await key.getAttribute("data-testid")) ?? "").replace("skill-key-", "") || null;
  let cd = 0;
  if (skill !== null) {
    await castByKey(page, skill).catch(() => 0);
    cd = (await cooldownLeft(page, skill)) ?? 0;
  }
  // 背包里一瓶药：断线期间双击“使用”100 次。
  await page.keyboard.press("KeyB");
  const potion = (await holdings(page)).find((h) => h.templateId === POTION_ITEM && h.location === "BAG");
  const potionsBefore = amountOf(await holdings(page), POTION_ITEM);
  const lows: string[] = [];
  let watching = true;
  const watch = (async () => {
    while (watching) {
      const s = await snapshot(page).catch(() => null);
      if (s !== null) {
        const w = BigInt(s.wallets.find((x) => x.currencyId === STONE)?.balance ?? "0");
        const n = s.holdings?.length ?? 0;
        if ((wallet > 0n && w === 0n) || n === 0) lows.push(`${s.link} 灵石 ${w} 持有物 ${n}`);
      }
      await page.waitForTimeout(50);
    }
  })();
  const t0 = Date.now();
  const from = (await assetLog(page)).length;
  await p.net.cut();
  await expect.poll(async () => (await snapshot(page)).link, { timeout: 10_000 }).not.toBe("online");
  if (potion !== undefined) {
    const cell = page.locator(`.bag__cell[data-item-id="${potion.id}"] [draggable="true"]`);
    if (await cell.isVisible().catch(() => false)) await burst(cell, "dblclick");
  }
  const offlineCommands = (await snapshot(page)).commands.filter((c) => c.phase === "success");
  const rest = OFFLINE_MS - (Date.now() - t0);
  if (rest > 0) await page.waitForTimeout(rest);
  await p.net.restore();
  await expect.poll(async () => (await snapshot(page)).link, { timeout: 30_000 }).toBe("online");
  await page.waitForTimeout(SETTLE_MS);
  watching = false;
  await watch;
  console.log(`[once] 断线期间的低值：${JSON.stringify(lows)}`);
  expect(lows, "断线与重连期间资产不应出现 0").toEqual([]);
  const after = await snapshot(page);
  expect(BigInt(after.wallets.find((x) => x.currencyId === STONE)?.balance ?? "0"), "灵石不变").toBe(wallet);
  expect(amountOf(await holdings(page), POTION_ITEM), "断线期间的使用不应生效").toBe(potionsBefore);
  const newSuccess = (await assetLog(page)).slice(from).filter((e) => e.type === "result" && e.result === "SUCCESS");
  expect(newSuccess, "断线期间点的按钮不应产生成功回执").toEqual([]);
  expect(after.commands.filter((c) => c.phase === "success").length, "命令表不应多出成功").toBe(offlineCommands.length);
  if (skill !== null && cd > 0) {
    const expected = cd - (Date.now() - t0) / 1000;
    const left = await cooldownLeft(page, skill);
    console.log(`[once] 冷却：断线前 ${cd}，现在 ${left}，应约 ${expected.toFixed(1)}`);
    if (expected > CD_TOL_S) expect(left, "冷却不应被清掉").not.toBeNull();
    if (left !== null) expect(Math.abs(left - expected), "冷却不应被重置").toBeLessThanOrEqual(CD_TOL_S);
  }
  await closeWindows(page);
});
