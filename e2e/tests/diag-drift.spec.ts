// DRIFT 诊断（2026-12-08，用户反馈：走动中被拉回约 4.4 米）。只在 SHJ_DIAG=1 时跑，不进日常全量。
// 甲按 p1 第 6 步的方式（按键转向、每 300 毫秒松开再按）来回走 20 秒；乙站在两端中间（两端都在 40 米可见范围内），
// 逐帧记下甲在乙画面里的位置（服务端广播、插值后的权威位置）。甲逐帧记下本地预测位置、按键、收发的 WebSocket 帧的
// 负载字段号与位置纠正。同一台机器、同一个时钟（Date.now），对齐后看两者的差从何时开始变大。
// 第二段（2026-12-08，服务端贴墙滑上线后）：甲斜着推西崖墙 20 秒，看沿墙滑两边是否一致。
// 结果写到 reports/e2e/diag-drift-<段名>.json（不进 git），并打印每 250 毫秒的偏差摘要。
import { expect, test, type Page } from "@playwright/test";
import { mkdirSync, writeFileSync } from "node:fs";
import { enterAs, openDevice, ROLE_JIA, ROLE_YI, type Player } from "../p1/players";
import { ensureAtW01Spawn } from "../p1/home";
import { CLIFF_APPROACH, cliffEdgeX, SPAWN } from "../p1/w01";
import { corrections, holdKeys, position, settle, walkTo, type Pos } from "../p1/world";
import { SHOT_DIR } from "./shots";
import { webBaseURL } from "./targets";

test.use({ baseURL: webBaseURL() });
test.skip(process.env["SHJ_DIAG"] !== "1", "诊断用例，只在 SHJ_DIAG=1 时跑");

const WALK_MS = 20_000;
const PAYLOAD_MIN_FIELD = 10;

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

/** 信封顶层的负载字段号（同 deploy-acceptance.spec.ts）。 */
function payloadField(buf: Uint8Array): number | null {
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
const MIDDLE: Pos = { x: (SPAWN.x + CLIFF_APPROACH.x) / 2, y: (SPAWN.y + CLIFF_APPROACH.y) / 2 };
/** 西崖那段乙站的位置：崖东面外 11 米、与 CLIFF_APPROACH 同纬度，甲沿墙南北滑 20 米以内都在 30 米内。 */
const WALL_WATCH: Pos = { x: 30, y: 80 };

interface Sample {
  readonly t: number;
  readonly x: number;
  readonly y: number;
}

/** 在页面里逐帧采样：甲取本地预测，乙取画面里名字为 name 的玩家实体位置。 */
async function startSampler(page: Page, mode: "self" | "other", name: string): Promise<void> {
  await page.evaluate(
    ({ mode, name }) => {
      type P = { x: number; y: number };
      type Ent = { name: string; kind: string; x: number; y: number };
      const w = window as unknown as { __diag: { t: number; x: number; y: number }[]; __diagStop: boolean; __diagKeys: { t: number; k: string; d: boolean }[]; __shjDebug?: { predicted(): P | null; entities(): Ent[] } };
      w.__diag = [];
      w.__diagKeys = [];
      w.__diagStop = false;
      const sample = (): void => {
        const d = w.__shjDebug;
        const p = mode === "self" ? (d?.predicted() ?? null) : (d?.entities().find((e) => e.kind === "player" && e.name === name) ?? null);
        if (p !== null) w.__diag.push({ t: Date.now(), x: p.x, y: p.y });
        if (!w.__diagStop) requestAnimationFrame(sample);
      };
      requestAnimationFrame(sample);
      if (mode === "self") {
        window.addEventListener("keydown", (e) => w.__diagKeys.push({ t: Date.now(), k: e.code, d: true }), true);
        window.addEventListener("keyup", (e) => w.__diagKeys.push({ t: Date.now(), k: e.code, d: false }), true);
      }
    },
    { mode, name },
  );
}

async function stopSampler(page: Page): Promise<{ samples: Sample[]; keys: { t: number; k: string; d: boolean }[] }> {
  return page.evaluate(() => {
    const w = window as unknown as { __diag: Sample[]; __diagStop: boolean; __diagKeys: { t: number; k: string; d: boolean }[] };
    w.__diagStop = true;
    return { samples: w.__diag, keys: w.__diagKeys };
  });
}

/** 记下这一页收发的二进制帧：时刻、方向、负载字段号、字节数。 */
function watchFrames(page: Page): { t: number; dir: "out" | "in"; field: number | null; bytes: number }[] {
  const frames: { t: number; dir: "out" | "in"; field: number | null; bytes: number }[] = [];
  page.on("websocket", (ws) => {
    const rec = (dir: "out" | "in") => (f: { payload: string | Buffer }) => {
      if (typeof f.payload === "string") return;
      frames.push({ t: Date.now(), dir, field: payloadField(new Uint8Array(f.payload)), bytes: f.payload.length });
    };
    ws.on("framesent", rec("out"));
    ws.on("framereceived", rec("in"));
  });
  return frames;
}

/**
 * 相邻两次采样间隔超过它就算空档（逐帧采样约 16 毫秒一次）：空档里不插值、如实报告。原先跨空档直线插值，
 * 甲走出乙的视野后乙那边没有采样，插出来的“服务端位置”是一条慢慢挪的直线（2026-12-18 西崖那次误判成服务端每秒只挪 0.8 米）。
 */
const GAP_MS = 200;
/** 固定时差的搜索范围（毫秒，两个方向）。 */
const DELAY_SEARCH_MS = 500;
/**
 * 最优时差本身的上限（总指挥 2026-12-18）：双向搜时差不能变相放宽，±500 毫秒在 4.5 米/秒下能吞掉 2.25 米真偏差。
 * 超过就单独报“时差异常”（哪一侧领先、多少毫秒），不算进位置偏差、也不判过。
 */
const LAG_MAX_MS = 200;

/** 时差的说法：正值乙所见落后甲预测，负值乙领先。 */
function lagText(d: number): string {
  return d === 0 ? "两边同步" : d > 0 ? `乙所见落后甲预测 ${d} 毫秒` : `乙所见领先甲预测 ${-d} 毫秒`;
}
/** 乙站的位置离甲不超过它（40 米可见范围留 10 米余量，总指挥 2026-12-18）。 */
const WATCH_MAX_M = 30;

/** 采样在时刻 t 的值：两侧采样间隔不超过 GAP_MS 时线性插值；落在空档里或范围外为 null。 */
function seenAt(seen: readonly Sample[], t: number): Pos | null {
  for (let i = 1; i < seen.length; i += 1) {
    const a = seen[i - 1] as Sample;
    const b = seen[i] as Sample;
    if (a.t <= t && t <= b.t) {
      if (b.t - a.t > GAP_MS) return null;
      const k = b.t === a.t ? 0 : (t - a.t) / (b.t - a.t);
      return { x: a.x + (b.x - a.x) * k, y: a.y + (b.y - a.y) * k };
    }
  }
  return null;
}

/** 采样空档（相对 t0 的毫秒）：开头没采到、中间间隔超过 GAP_MS、结尾没采到。 */
function gapsOf(samples: readonly Sample[], t0: number, tEnd: number): { from: number; to: number }[] {
  const out: { from: number; to: number }[] = [];
  const first = samples[0];
  if (first === undefined) return [{ from: 0, to: tEnd - t0 }];
  if (first.t - t0 > GAP_MS) out.push({ from: 0, to: first.t - t0 });
  for (let i = 1; i < samples.length; i += 1) {
    const a = samples[i - 1] as Sample;
    const b = samples[i] as Sample;
    if (b.t - a.t > GAP_MS) out.push({ from: a.t - t0, to: b.t - t0 });
  }
  const last = samples[samples.length - 1] as Sample;
  if (tEnd - last.t > GAP_MS) out.push({ from: last.t - t0, to: tEnd - t0 });
  return out;
}

let jia: Player;
let yi: Player;
/** 甲的收发帧：进世界之前就挂上监听，才抓得到同一条 WebSocket。 */
let frames: { t: number; dir: "out" | "in"; field: number | null; bytes: number }[] = [];

test.beforeAll(async ({ browser, request }) => {
  test.setTimeout(240_000);
  jia = await openDevice(browser, "e2e-diag-jia");
  yi = await openDevice(browser, "e2e-diag-yi");
  frames = watchFrames(jia.page);
  await enterAs(jia, request, ROLE_JIA);
  await enterAs(yi, request, ROLE_YI);
  await ensureAtW01Spawn(jia.page);
  await ensureAtW01Spawn(yi.page);
});

test.afterAll(async () => {
  await jia.context.close();
  await yi.context.close();
});

/** 一段采样：act 期间甲本地预测与乙所见逐帧记录，算乙的显示延迟、扣掉后的剩余偏差和纠正，写 reports/e2e/diag-drift-<label>.json。 */
/** 甲停稳、乙看到的甲与甲的本地预测重合（0.1 米内）再开始量：免得把走到起点那一下的余波算进去（2026-12-18 西崖段开头 100 毫秒 1.7 米）。 */
async function settleBoth(jiaName: string): Promise<void> {
  await settle(jia.page);
  const gap = async (): Promise<number> => {
    const mine = await jia.page.evaluate(() => (window as unknown as { __shjDebug?: { predicted(): { x: number; y: number } | null } }).__shjDebug?.predicted() ?? null);
    const seen = await yi.page.evaluate((n) => (window as unknown as { __shjDebug?: { entities(): { name: string; kind: string; x: number; y: number }[] } }).__shjDebug?.entities().find((e) => e.kind === "player" && e.name === n) ?? null, jiaName);
    return mine === null || seen === null ? Number.POSITIVE_INFINITY : Math.hypot(mine.x - seen.x, mine.y - seen.y);
  };
  await expect.poll(gap, { timeout: 10_000, message: "开始量之前乙看到的甲与甲的预测应重合" }).toBeLessThanOrEqual(0.1);
}

async function measure(label: string, jiaName: string, act: (t0: number) => Promise<void>): Promise<{ fixes: readonly unknown[]; maxResidualM: number }> {
  await settleBoth(jiaName);
  frames.length = 0;
  const before = (await corrections(jia.page)).length;
  const t0 = Date.now();
  await startSampler(jia.page, "self", jiaName);
  await startSampler(yi.page, "other", jiaName);
  await act(t0);
  const tEnd = Date.now();
  await jia.page.waitForTimeout(1_000);
  const mine = await stopSampler(jia.page);
  const seen = (await stopSampler(yi.page)).samples;
  const fixes = (await corrections(jia.page)).slice(before);
  const watcher = await position(yi.page);
  const farthestM = Math.max(0, ...mine.samples.map((m) => Math.hypot(m.x - watcher.x, m.y - watcher.y)));
  const seenGaps = gapsOf(seen, t0, tEnd);
  const mineGaps = gapsOf(mine.samples, t0, tEnd);
  console.log(`[${label}] 乙站在 ${watcher.x.toFixed(1)},${watcher.y.toFixed(1)}；甲离乙最远 ${farthestM.toFixed(1)} 米`);
  console.log(`[${label}] 乙那边的采样空档（毫秒）：${seenGaps.map((g) => `${g.from}–${g.to}`).join(" ") || "无"}；甲本地预测的空档：${mineGaps.map((g) => `${g.from}–${g.to}`).join(" ") || "无"}`);
  // 每 250 毫秒：甲的预测位置与乙看到的甲（同一时刻比较，含乙那边约 2 个 tick 的插值滞后）。
  const rows: { t: number; mine: Pos; seen: Pos | null; errM: number | null }[] = [];
  for (let t = t0; t <= tEnd + 1_000; t += 250) {
    const m = seenAt(mine.samples, t);
    if (m === null) continue;
    const s = seenAt(seen, t);
    rows.push({ t: t - t0, mine: m, seen: s, errM: s === null ? null : Math.round(Math.hypot(m.x - s.x, m.y - s.y) * 100) / 100 });
  }
  // 乙所见与甲预测的固定时差：在 −500…500 毫秒里找让“甲 t−d 时刻的预测”与“乙 t 时刻看到的”最接近的 d，扣掉后看剩余偏差。
  // 负值是乙看到的权威位置领先甲的本地预测（2026-12-18 西崖段：移动中乙一直领先约 190 毫秒，偏差随速度成比例、停下归零、
  // 没有纠正；原先只搜 0–500 毫秒，最优卡在 0，这段时差全被算成了偏差）。
  let best = { d: 0, meanM: Number.POSITIVE_INFINITY };
  for (let d = -DELAY_SEARCH_MS; d <= DELAY_SEARCH_MS; d += 10) {
    let sum = 0;
    let n = 0;
    for (const s of seen) {
      const m = seenAt(mine.samples, s.t - d);
      if (m === null) continue;
      sum += Math.hypot(m.x - s.x, m.y - s.y);
      n += 1;
    }
    if (n > 0 && sum / n < best.meanM) best = { d, meanM: sum / n };
  }
  const residual = seen
    .map((s) => {
      const m = seenAt(mine.samples, s.t - best.d);
      return m === null ? null : { t: s.t - t0, errM: Math.round(Math.hypot(m.x - s.x, m.y - s.y) * 100) / 100 };
    })
    .filter((r): r is { t: number; errM: number } => r !== null);
  const maxResidualM = residual.length === 0 ? Number.NaN : Math.max(...residual.map((r) => r.errM));
  const moveOut = frames.filter((f) => f.dir === "out").map((f) => f.t);
  const gaps = moveOut.slice(1).map((t, i) => t - (moveOut[i] as number));
  console.log(`[${label}] 乙所见相对甲预测的时差约 ${best.d} 毫秒（负值为乙领先）；扣掉后平均偏差 ${best.meanM.toFixed(2)} 米，最大 ${maxResidualM.toFixed(2)} 米`);
  console.log(`[${label}] 甲发出帧 ${moveOut.length} 条，间隔 p50 ${[...gaps].sort((a, b) => a - b)[Math.floor(gaps.length / 2)] ?? "-"} 毫秒，最短 ${Math.min(...gaps)} 毫秒`);
  const report = { label, t0, jiaName, watcher, farthestM, seenGaps, mineGaps, lagMs: best.d, lagMaxMs: LAG_MAX_MS, observerDelayMs: best.d, residual, corrections: fixes, rows, keys: mine.keys.map((k) => ({ ...k, t: k.t - t0 })), frames: frames.map((f) => ({ ...f, t: f.t - t0 })) };
  mkdirSync(SHOT_DIR, { recursive: true });
  writeFileSync(`${SHOT_DIR}diag-drift-${label}.json`, JSON.stringify(report, null, 1));
  console.log(`[${label}] 纠正：${JSON.stringify(fixes)}`);
  console.log(`[${label}] 偏差（每 250 毫秒，米）：${rows.map((r) => `${(r.t / 1000).toFixed(2)}s:${r.errM ?? "-"}`).join(" ")}`);
  expect.soft(farthestM, `甲离乙不超过 ${WATCH_MAX_M} 米（场景前提：乙一直看得见甲）`).toBeLessThanOrEqual(WATCH_MAX_M);
  console.log(`[${label}] 时差 lag=${best.d} 毫秒（${lagText(best.d)}；上限 ±${LAG_MAX_MS}）`);
  expect.soft(Math.abs(best.d), `时差异常：${lagText(best.d)}，超过 ${LAG_MAX_MS} 毫秒（位置偏差是扣掉这段时差后算的，这一项单独看）`).toBeLessThanOrEqual(LAG_MAX_MS);
  return { fixes, maxResidualM };
}

async function jiaNameOf(): Promise<string> {
  const name = await jia.page.evaluate(() => (window as unknown as { __shjDebug?: { self(): { name: string } | null } }).__shjDebug?.self()?.name ?? "");
  expect(name, "读到甲的名字").not.toBe("");
  return name;
}

test("DRIFT 诊断：甲来回走 20 秒，乙在中间看甲的权威位置，对齐两者", async () => {
  test.setTimeout(180_000);
  await walkTo(yi.page, MIDDLE, { arriveM: 2 });
  await walkTo(jia.page, SPAWN, { arriveM: 2 });
  const ends = [CLIFF_APPROACH, SPAWN] as const;
  await measure("walk", await jiaNameOf(), async (t0) => {
    for (let i = 0; Date.now() < t0 + WALK_MS; i += 1) await walkTo(jia.page, ends[i % 2] as Pos, { arriveM: 2, timeoutMs: 60_000 });
  });
  await walkTo(jia.page, SPAWN, { arriveM: 2 });
  await walkTo(yi.page, SPAWN, { arriveM: 2 });
});

// 贴墙滑（服务端 32dc99d9，rules/geom.Slide；客户端 walkDirection）：西崖东边是一条略斜的墙（18,62)→(20,100)。
// 键盘方向是屏幕方向，A 单按 = 世界 (−1,+1)、S 单按 = 世界 (−1,−1)，都斜 45° 推墙、沿墙往北或往南滑；
// A+S = 世界正西，几乎垂直撞这面斜墙（按轴滑会停住）。三种轮换 20 秒，期望 0 条纠正。
const WALL_PUSH: readonly { readonly keys: readonly string[]; readonly ms: number }[] = [
  { keys: ["KeyA"], ms: 3_000 },
  { keys: ["KeyS"], ms: 3_000 },
  { keys: ["KeyA", "KeyS"], ms: 1_500 },
  { keys: ["KeyS"], ms: 2_000 },
  { keys: ["KeyA"], ms: 3_000 },
];

test("DRIFT 诊断：甲斜着推西崖墙 20 秒（沿墙滑、正撞、来回换向），乙看甲，期望没有纠正", async () => {
  test.setTimeout(180_000);
  await walkTo(yi.page, WALL_WATCH, { arriveM: 2, timeoutMs: 120_000 });
  await walkTo(jia.page, CLIFF_APPROACH, { arriveM: 1.5 });
  const { fixes, maxResidualM } = await measure("wall", await jiaNameOf(), async (t0) => {
    for (let i = 0; Date.now() < t0 + WALK_MS; i += 1) {
      const seg = WALL_PUSH[i % WALL_PUSH.length] as (typeof WALL_PUSH)[number];
      await holdKeys(jia.page, seg.keys, seg.ms);
    }
  });
  const p = await position(jia.page);
  console.log(`[wall] 结束位置 ${p.x.toFixed(2)},${p.y.toFixed(2)}；西崖东边此处 x=${cliffEdgeX(p.y).toFixed(2)}`);
  expect.soft(fixes, "斜推墙 20 秒没有位置纠正").toEqual([]);
  expect.soft(maxResidualM, "扣掉乙的显示延迟后偏差不超过 0.5 米").toBeLessThanOrEqual(0.5);
  await walkTo(jia.page, SPAWN, { arriveM: 2 });
  await walkTo(yi.page, SPAWN, { arriveM: 2 });
});
