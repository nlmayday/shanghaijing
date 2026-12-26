// 部署验收（2026-12-02 起，总指挥要求每次部署后跑）：
// 1. 进图后收到的第一帧世界数据必须是快照：连续进图 10 次，从 WebSocket 原始帧里读信封的负载字段号统计；
// 2. Tab 切换目标：走到练功点附近，Tab 选中怪、再 Tab 换一个，两种 PC 尺寸各截一张；测完走回营地。
// 截图写到 reports/e2e/（不进 git）。
import { expect, test, type Page } from "@playwright/test";
import { shot, VIEWPORTS } from "./shots";
import { LOCAL_DIST_LAUNCH_ARGS, localDistDir, serveLocalDist } from "./local-dist";
import { webBaseURL } from "./targets";
import { enterFreshWorld, FRESH_HUD_ROLE } from "./tutorial-run";

// 还没部署的前端改动：设 SHJ_LOCAL_DIST=web/dist（先 pnpm run build:devhost），见 local-dist.ts。
test.use({ baseURL: webBaseURL(), ...(localDistDir() === null ? {} : { launchOptions: { args: [...LOCAL_DIST_LAUNCH_ARGS] } }) });
// 还没部署的前端改动用本机构建（SHJ_LOCAL_DIST），新号走教学要读带 tutorial() 的调试对象。
test.beforeEach(async ({ context }) => serveLocalDist(context));

// 每次运行新注册、走完教学的号（总指挥 2026-12-26）：共用号“wire”停在教学第 1 步（没有目标框、小地图），又站在怪堆旁会被打死。
const ROLE = FRESH_HUD_ROLE;
const ENTRIES = 10;
/** 信封（common.proto Envelope）负载里的世界数据：world_snapshot = 200，world_tick_update = 201。 */
const WORLD_SNAPSHOT = 200;
const WORLD_TICK_UPDATE = 201;
const WORLD_FIELDS: ReadonlySet<number> = new Set([WORLD_SNAPSHOT, WORLD_TICK_UPDATE]);
/** 负载 oneof 的字段号从 10 起（握手 10、心跳 12……），信封头部字段都小于 10。 */
const PAYLOAD_MIN_FIELD = 10;

/** 读 protobuf 变长整数，返回值与新偏移。 */
function varint(buf: Uint8Array, at: number): [number, number] {
  let value = 0;
  let shift = 0;
  let i = at;
  for (;;) {
    const b = buf[i] ?? 0;
    i += 1;
    value += (b & 0x7f) * 2 ** shift;
    if ((b & 0x80) === 0) return [value, i];
    shift += 7;
  }
}

/** 一帧信封的负载字段号（只读顶层字段，不解负载内容）；读不出来为 null。 */
export function payloadField(buf: Uint8Array): number | null {
  let i = 0;
  while (i < buf.length) {
    const [tag, next] = varint(buf, i);
    const field = Math.floor(tag / 8);
    const wire = tag % 8;
    i = next;
    if (field >= PAYLOAD_MIN_FIELD) return field;
    if (wire === 0) i = varint(buf, i)[1];
    else if (wire === 2) {
      const [len, after] = varint(buf, i);
      i = after + len;
    } else if (wire === 1) i += 8;
    else if (wire === 5) i += 4;
    else return null;
  }
  return null;
}

/** 从页面打开起记下第一帧世界数据的负载字段号。 */
function watchFirstWorldFrame(page: Page): () => number | null {
  let first: number | null = null;
  page.on("websocket", (ws) => {
    ws.on("framereceived", (frame) => {
      if (first !== null || typeof frame.payload === "string") return;
      const field = payloadField(new Uint8Array(frame.payload));
      if (field !== null && WORLD_FIELDS.has(field)) first = field;
    });
  });
  return () => first;
}

test("进图后第一帧世界数据是快照：连续进图 10 次", async ({ browser, request }) => {
  test.setTimeout(ENTRIES * 60_000);
  const firsts: (number | null)[] = [];
  for (let n = 0; n < ENTRIES; n += 1) {
    const context = await browser.newContext({ baseURL: webBaseURL() });
    await serveLocalDist(context);
    const page = await context.newPage();
    const first = watchFirstWorldFrame(page);
    await enterFreshWorld(page, request, ROLE);
    await expect.poll(first, { timeout: 10_000 }).not.toBeNull();
    firsts.push(first());
    await context.close();
  }
  const snapshotFirst = firsts.filter((f) => f === WORLD_SNAPSHOT).length;
  console.log(`进图 ${ENTRIES} 次，第一帧是快照 ${snapshotFirst} 次；逐次字段号：${JSON.stringify(firsts)}`);
  expect(firsts, "每次进图的第一帧世界数据都应是 world_snapshot（200）").toEqual(Array.from({ length: ENTRIES }, () => WORLD_SNAPSHOT));
});

const TOWARD_SPOT = ["KeyD", "KeyW"] as const;
const BACK_TO_CAMP = ["KeyA", "KeyS"] as const;
const WALK_MS = 6_000;

async function hold(page: Page, keys: readonly string[], ms: number): Promise<void> {
  for (const k of keys) await page.keyboard.down(k);
  await page.waitForTimeout(ms);
  for (const k of keys) await page.keyboard.up(k);
}

for (const vp of VIEWPORTS) {
  test(`Tab 切换目标：选中一只怪，再 Tab 换一只（${vp.tag}）`, async ({ page, request }) => {
    test.setTimeout(120_000);
    await page.setViewportSize(vp.size);
    await enterFreshWorld(page, request, ROLE);
    await hold(page, TOWARD_SPOT, WALK_MS);
    const target = page.getByTestId("hud-slot-target");
    // 方案 C 的 HUD（d0b62023）没选中目标时不显示目标框，Tab 选中后才出现。
    await page.keyboard.press("Tab");
    await expect(target).toBeVisible({ timeout: 5_000 });
    const firstName = await target.textContent();
    await shot(page, `accept-tab-1-${vp.tag}`);
    await page.keyboard.press("Tab");
    await page.waitForTimeout(500);
    await shot(page, `accept-tab-2-${vp.tag}`);
    console.log(`Tab 两次：${firstName ?? ""} → ${(await target.textContent()) ?? ""}`);
    await page.keyboard.press("Escape");
    await hold(page, BACK_TO_CAMP, WALK_MS);
  });
}
