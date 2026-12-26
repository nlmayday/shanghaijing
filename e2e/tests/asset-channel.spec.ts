// P2-B04 资产通道联调（开发机）：进世界后收到容器与钱包两类视图；发一条整理背包命令，先收到待处理、再收到带
// pending_cleared 的终态；同一个 request_id 原样重发收到“处理中”或原结果；结果查询查得到终态；断线重连后在途命令带上并得出终态。
// 读写都经开发构建的探针 window.__shjAsset（web/src/world/asset-probe.ts，正式构建没有）。
// 终态断言写成“NOT_IMPLEMENTED 的最终失败或成功之一”：B04 部署时处理函数还没登记，所有资产命令回
// FAILED_FINAL NOT_IMPLEMENTED；B05（背包）接通后命令会成功，这条用例不必再改。
// 还没部署的前端改动：设 SHJ_LOCAL_DIST=web/dist（先 pnpm run build:devhost），见 local-dist.ts。
import { expect, test, type BrowserContext, type Page } from "@playwright/test";
import { LOCAL_DIST_LAUNCH_ARGS, localDistDir, serveLocalDist } from "./local-dist";
import { webBaseURL } from "./targets";
import { freshAccount } from "./accounts";
import { ensureCharacter, enterWorld } from "./world-entry";

test.use({ baseURL: webBaseURL(), ...(localDistDir() === null ? {} : { launchOptions: { args: [...LOCAL_DIST_LAUNCH_ARGS] } }) });

// 自己的用途名：每次运行换新号（freshAccount），不能和别的用例共用（“wire”给地图设置、部署验收等用例复用）。
const ROLE = "asset-channel";
const TERMINAL_MS = 15_000;
/**
 * 发哪种命令：claim 全部领取奖励暂存（默认，不带目标 ID）或 sort 整理背包（SHJ_ASSET_COMMAND=sort）。
 * 背包没建时容器 ID 为空，整理背包的目标为空串，服务端在受理时就回 INVALID_ARGUMENT（2026-12-08 实测），所以默认用领取。
 */
const COMMAND = process.env["SHJ_ASSET_COMMAND"] === "sort" ? "sort" : "claim";

interface LogEntry {
  readonly type: "view" | "result" | "query" | "error";
  readonly envelopeRequestId: string;
  readonly requestId: string;
  readonly full: boolean;
  readonly kinds: readonly string[];
  readonly containerKinds: readonly string[];
  readonly walletCount: number;
  readonly pending: readonly string[];
  readonly pendingCleared: readonly string[];
  readonly result: string;
  readonly errorCode: string;
  readonly status: string;
}

interface Snapshot {
  readonly link: string;
  readonly loaded: readonly string[];
  readonly containers: readonly { readonly kind: string; readonly id: string; readonly capacity: number }[];
  readonly wallets: readonly { readonly currencyId: string; readonly balance: string }[];
  readonly commands: readonly { readonly key: string; readonly requestId: string; readonly phase: string; readonly errorCode: string }[];
  readonly pendingMarks: readonly string[];
}

const snapshot = (page: Page): Promise<Snapshot> => page.evaluate(() => (window as unknown as { __shjAsset: { snapshot(): Snapshot } }).__shjAsset.snapshot());
const log = (page: Page): Promise<readonly LogEntry[]> => page.evaluate(() => (window as unknown as { __shjAsset: { log(): readonly LogEntry[] } }).__shjAsset.log());

/**
 * 终态：成功、业务拒绝或最终失败都算。这条用例验的是通道（待处理、终态、重发、查询、重连），不验领取本身的业务结果；
 * 2026-12-26 起新号空的奖励暂存领取回 REJECTED BAG_FULL（已报后端），照样是终态。
 */
const TERMINAL_RESULTS = new Set(["SUCCESS", "REJECTED", "FAILED_FINAL"]);
const isTerminal = (e: LogEntry): boolean => TERMINAL_RESULTS.has(e.result);

async function sendCommand(page: Page): Promise<string> {
  await expect.poll(async () => (await snapshot(page)).link, { timeout: TERMINAL_MS }).toBe("online");
  const id = await page.evaluate((kind) => {
    const p = (window as unknown as { __shjAsset: { sortBag(): string | null; claimAll(): string | null } }).__shjAsset;
    return kind === "claim" ? p.claimAll() : p.sortBag();
  }, COMMAND);
  expect(id, "资产命令没发出去（视图没到或被拦）").not.toBeNull();
  return id ?? "";
}

async function resultsOf(page: Page, requestId: string): Promise<LogEntry[]> {
  return (await log(page)).filter((e) => e.type === "result" && e.requestId === requestId);
}

/** 断网开关：经 routeWebSocket 转发游戏连接，cut 时把转发中的连接两头都关掉（与 p1/players.ts 同一做法）。 */
let upFrames = 0;
async function installNetSwitch(context: BrowserContext): Promise<{ cut(): Promise<void>; restore(): void }> {
  let offline = false;
  const live = new Set<() => Promise<void>>();
  await context.routeWebSocket(/.*/u, (ws) => {
    if (offline) {
      void ws.close();
      return;
    }
    const server = ws.connectToServer();
    const drop = async (): Promise<void> => {
      live.delete(drop);
      await Promise.allSettled([ws.close(), server.close()]);
    };
    live.add(drop);
    ws.onMessage((m) => {
      upFrames += 1;
      if (!offline) server.send(m);
    });
    server.onMessage((m) => {
      if (!offline) ws.send(m);
    });
    ws.onClose(() => void drop());
    server.onClose(() => void drop());
  });
  return {
    async cut() {
      offline = true;
      await Promise.allSettled([...live].map((drop) => drop()));
    },
    restore() {
      offline = false;
    },
  };
}

test("资产通道：视图、待处理与终态、同 ID 重发、结果查询、断线重连", async ({ page, request }) => {
  test.setTimeout(150_000);
  // 每次用新注册的号：共用号的背包会被走查的掉落塞满，领取奖励暂存就回 BAG_FULL（2026-12-26 实测），用例不依赖历史状态。
  await freshAccount(request, ROLE);
  await ensureCharacter(request, ROLE);
  await serveLocalDist(page.context());
  const net = await installNetSwitch(page.context());
  await enterWorld(page, request, ROLE, { openDebug: false });
  await page.waitForFunction(() => (window as unknown as { __shjAsset?: unknown }).__shjAsset !== undefined, undefined, { timeout: 15_000 });

  // 1. 进世界后收到容器与钱包两类视图
  await expect.poll(async () => (await snapshot(page)).loaded, { timeout: TERMINAL_MS }).toEqual(expect.arrayContaining(["CONTAINERS", "WALLETS"]));
  const first = await snapshot(page);
  console.log("[asset] 视图：", JSON.stringify({ containers: first.containers, wallets: first.wallets, loaded: first.loaded }));
  const fullViews = (await log(page)).filter((e) => e.type === "view" && e.full);
  expect(fullViews.length).toBeGreaterThan(0);
  expect(first.containers.some((c) => c.kind === "BAG")).toBe(true);

  // 2. 发命令：先 pending，再带 pending_cleared 的终态
  const id = await sendCommand(page);
  await expect.poll(async () => (await resultsOf(page, id)).length, { timeout: TERMINAL_MS }).toBeGreaterThan(0);
  const entries = await log(page);
  const pendingAt = entries.findIndex((e) => e.pending.includes(id));
  const resultAt = entries.findIndex((e) => e.type === "result" && e.requestId === id);
  const clearedAt = entries.findIndex((e) => e.pendingCleared.includes(id));
  const result = entries[resultAt];
  console.log("[asset] 命令：", JSON.stringify({ id, pendingAt, resultAt, clearedAt, result }));
  expect(pendingAt, "没收到带待处理标记的视图").toBeGreaterThanOrEqual(0);
  expect(pendingAt).toBeLessThanOrEqual(resultAt);
  expect(clearedAt, "终态没带 pending_cleared").toBeGreaterThanOrEqual(0);
  expect(result !== undefined && isTerminal(result), `应收到终态（成功、拒绝或最终失败）：${JSON.stringify(result)}`).toBe(true);
  await expect.poll(async () => (await snapshot(page)).commands.find((c) => c.requestId === id)?.phase).toMatch(/^(failed|success|rejected)$/u);
  expect((await snapshot(page)).pendingMarks).not.toContain(id);

  // 3. 同一个 request_id 原样重发：收到“处理中”（带待处理的视图）或原结果
  const before = (await log(page)).length;
  await page.evaluate((rid) => (window as unknown as { __shjAsset: { resend(r: string): void } }).__shjAsset.resend(rid), id);
  await expect.poll(async () => (await log(page)).slice(before).filter((e) => e.requestId === id || e.envelopeRequestId === id || e.pending.includes(id)).length, { timeout: TERMINAL_MS }).toBeGreaterThan(0);
  const resent = (await log(page)).slice(before).filter((e) => e.requestId === id || e.envelopeRequestId === id || e.pending.includes(id));
  console.log("[asset] 同 ID 重发：", JSON.stringify(resent));
  expect(resent.some((e) => (e.type === "result" && e.result === result?.result && e.errorCode === result?.errorCode) || e.pending.includes(id))).toBe(true);

  // 4. 发出命令后立刻断线，重连后在途命令带上并得出终态
  const id2 = await sendCommand(page);
  await net.cut();
  await expect.poll(async () => (await snapshot(page)).link, { timeout: TERMINAL_MS }).not.toBe("online");
  net.restore();
  await expect.poll(async () => (await snapshot(page)).link, { timeout: 60_000 }).toBe("online").catch(async (e: unknown) => {
    console.log("[asset] 重连未完成：", JSON.stringify(await snapshot(page)), JSON.stringify((await log(page)).slice(-8)));
    throw e;
  });
  // 断线前命令没送到服务端，或服务端没留下结果（NOT_IMPLEMENTED 不落库）时，重连后的查询回 NOT_FOUND，命令转“可重试”；
  // 这时按原 request_id 再点一次（资产层不自动重发，DEC-2026-162），应得出终态。
  await expect.poll(async () => (await snapshot(page)).commands.find((c) => c.requestId === id2)?.phase, { timeout: TERMINAL_MS }).toMatch(/^(failed|success|rejected|retryable)$/u);
  const afterReconnect = (await snapshot(page)).commands.find((c) => c.requestId === id2);
  console.log("[asset] 重连后：", JSON.stringify(afterReconnect));
  const upBefore = upFrames;
  if (afterReconnect?.phase === "retryable") expect(await sendCommand(page)).toBe(id2);
  await page.waitForTimeout(1000);
  console.log("[asset] 重发上行帧数：", upFrames - upBefore);
  await expect
    .poll(async () => (await snapshot(page)).commands.find((c) => c.requestId === id2)?.phase, { timeout: TERMINAL_MS })
    .toMatch(/^(failed|success|rejected)$/u)
    .catch(async (e: unknown) => {
      console.log("[asset] 重连后未得出终态：", JSON.stringify((await log(page)).filter((x) => x.requestId === id2 || x.envelopeRequestId === id2 || x.pending.includes(id2))));
      throw e;
    });
  const after = (await log(page)).filter((e) => e.requestId === id2);
  const final = (await snapshot(page)).commands.find((c) => c.requestId === id2);
  console.log("[asset] 重连：", JSON.stringify({ id2, final, entries: after }));
  expect(after.some((e) => (e.type === "result" || e.type === "query") && isTerminal(e))).toBe(true);
  expect((await snapshot(page)).pendingMarks).not.toContain(id2);

  // 5. 结果查询查得到第 2 步那条命令的终态（放最后：2026-12-08 开发机上 NOT_IMPLEMENTED 的结果没有落库，查询回 NOT_FOUND，
  //    这一步会失败，等后端把终态写进结果表；前几步的结论不受影响）
  const beforeQuery = (await log(page)).length;
  await page.evaluate((rid) => (window as unknown as { __shjAsset: { query(r: string): void } }).__shjAsset.query(rid), id);
  await expect.poll(async () => (await log(page)).slice(beforeQuery).find((e) => e.type === "query" && e.requestId === id)?.status ?? "", { timeout: TERMINAL_MS }).not.toBe("");
  const reply = (await log(page)).slice(beforeQuery).find((e) => e.type === "query" && e.requestId === id);
  console.log("[asset] 查询：", JSON.stringify(reply));
  expect(reply?.status).toBe("FOUND");
  expect(reply !== undefined && isTerminal(reply)).toBe(true);
});
