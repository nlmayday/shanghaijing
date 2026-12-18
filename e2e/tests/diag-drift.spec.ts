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
import { CLIFF_APPROACH, cliffEdgeX, FAR_FROM_QUIET, QUIET, SPAWN } from "../p1/w01";
import { corrections, holdKeys, position, settle, walkLine, walkTo, type Pos } from "../p1/world";
import { SHOT_DIR } from "./shots";
import { LOCAL_DIST_LAUNCH_ARGS, localDistDir } from "./local-dist";
import { classify, farthestBefore, markJitter, type Point, type Residual } from "./diag-residual";
import { webBaseURL } from "./targets";

test.use({ baseURL: webBaseURL(), ...(localDistDir() === null ? {} : { launchOptions: { args: [...LOCAL_DIST_LAUNCH_ARGS] } }) });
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
/**
 * 西崖东面南端（blk_qh_1 折点 (18.7,63.6)）：甲贴墙往南滑，有时会越过 y≈70 的凸起、一路滑出南角（服务端与客户端一致、合法），
 * 低于它就算推墙段合法结束、不再推（总指挥 2026-12-18）。
 */
const CLIFF_SOUTH_END_Y = 63.6;
/**
 * 从南角外回出生点走东边：直接 walkTo 出生点会经营地西路口 (13,39)，路上有怪，甲被打死后在复活点、走不回来（2026-12-18 两次误判）。
 * 先沿崖南往东到崖东南的空地，再到 QUIET，再回出生点。
 */
const SOUTH_CORNER_RETURN: readonly Pos[] = [{ x: 24, y: 60 }, QUIET];
/** 西崖东面北端（blk_qh_1 折点 (20.8,98.4)，再往北崖边折向西）：贴墙往北滑越过它同样算合法结束（2026-12-18 滑到北边 (9.9,101.6) 回不来）。 */
const CLIFF_NORTH_END_Y = 98.4;
/** 从北角外回去：先沿崖北边外往东，再经 FAR_FROM_QUIET 与 QUIET 之间那条无阻挡的直路南下。 */
const NORTH_CORNER_RETURN: readonly Pos[] = [{ x: 24, y: 103 }, FAR_FROM_QUIET, QUIET];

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

/** 信封负载字段号：MoveIntent、MoveStop（proto/shj/v1/common.proto）。 */
const MOVE_INTENT_FIELD = 102;
const MOVE_STOP_FIELD = 103;

/**
 * 甲发出的移动帧里能读到的东西。协议里没有客户端时间戳（Envelope 只有 seq、ack、request_id、server_tick，
 * MoveIntent 只有 seq、direction/path、reported_position），所以只能记发出时刻（Playwright framesent）与两级序号。
 */
interface MoveFrame {
  readonly kind: "intent" | "stop";
  readonly envSeq: number | null;
  readonly moveSeq: number | null;
  /** 方向移动的角度（千分度）；点地移动与停下为 null。 */
  readonly angleMdeg: number | null;
}

interface Frame {
  readonly t: number;
  readonly dir: "out" | "in";
  readonly field: number | null;
  readonly bytes: number;
  readonly move?: MoveFrame;
  /** 收到的帧的信封 server_tick（字段 5）。 */
  readonly serverTick?: number;
}

/** 逐个读一层消息的字段：返回 [字段号, 线类型, varint 值或子消息字节]。 */
function* fieldsOf(buf: Uint8Array): Generator<[number, number, number | Uint8Array]> {
  let i = 0;
  while (i < buf.length) {
    const [tag, next] = varint(buf, i);
    const field = Math.floor(tag / 8);
    const wire = tag % 8;
    i = next;
    if (wire === 0) {
      const [v, after] = varint(buf, i);
      i = after;
      yield [field, wire, v];
    } else if (wire === 2) {
      const [len, after] = varint(buf, i);
      yield [field, wire, buf.subarray(after, after + len)];
      i = after + len;
    } else if (wire === 1) i += 8;
    else if (wire === 5) i += 4;
    else return;
  }
}


/**
 * 甲本段的移速（米/秒）：每个 SPEED_WINDOW_MS 窗口内走过的直线距离 ÷ 时间，取 95 分位。不取最大：一次纠正回拉或服务端重启的跳点
 * 能把最大值抬到几十米/秒，放宽陈旧采样的上限（2026-12-18 部署中途那一跑量出 34 米/秒）。
 */
function topSpeedMps(samples: readonly Sample[]): number {
  const speeds: number[] = [];
  let j = 0;
  for (let i = 0; i < samples.length; i += 1) {
    const a = samples[i] as Sample;
    while (j < samples.length && (samples[j] as Sample).t - a.t < SPEED_WINDOW_MS) j += 1;
    if (j >= samples.length) break;
    const b = samples[j] as Sample;
    speeds.push((Math.hypot(b.x - a.x, b.y - a.y) * 1000) / (b.t - a.t));
  }
  if (speeds.length === 0) return 0;
  speeds.sort((x, y) => x - y);
  return speeds[Math.floor((speeds.length - 1) * SPEED_PERCENTILE)] as number;
}

function envelopeTick(buf: Uint8Array): number | undefined {
  for (const [f, , v] of fieldsOf(buf)) if (f === 5 && typeof v === "number") return v;
  return undefined;
}

/** WorldTickUpdate 的信封负载字段号；服务端 tick 频率（data/config/world/params WORLD-RUNTIME-V1 tick_hz 20）。 */
const WORLD_TICK_UPDATE_FIELD = 201;
const TICK_MS = 50;
/** 甲的预测每帧最多推进这么多毫秒（web/src/world/predict/predict-config.json maxStepMs）：帧间隔超过它的部分丢掉，预测落后服务端。 */
const PREDICT_MAX_STEP_MS = 100;
/** 乙手里最新的 tick 比按中位到达偏移该到的时刻晚了这么久，就算在等迟到的包（正常 0–50 毫秒，一个 tick 内）。 */
const YI_STALE_MS = 65;
/**
 * 等迟到包的采样另有上限（总指挥 2026-12-18）：0.5 米 + 甲的移速 × 超出一个 tick（50 毫秒）的陈旧时间，包晚到能解释的偏差放过，
 * 超出的仍算位置分歧；这类采样占比不超过 15%，超了报网络抖动、不判位置分歧。
 */
const STALE_BASE_M = 0.5;
const STALE_MAX_SHARE = 0.15;
/** 算陈旧度时本段前后各多取这么久的更新（开头的采样要有前一条可比）。 */
const STALE_CONTEXT_MS = 1_000;
/**
 * 测试进程看到 WebSocket 帧之后，乙的页面要再过一会儿才把它画进实体（同一帧到达后的采样偏差还在沿原斜率涨）：
 * 到达后这么久之内的采样仍按上一条算陈旧度（2026-12-18 第 5 跑两个“超出”都在成串到达后 12 毫秒内）。
 */
const YI_APPLY_MS = 20;
/** 局部抖动（总指挥 2026-12-18）：以每个采样为中心取 1 秒窗口，窗口里陈旧占比超过 30% 的记抖动采样，只报告不断言。 */
const JITTER_RULE = { windowMs: 1_000, maxShare: 0.3 } as const;
/** 量甲移速的窗口：取本段采样里 200 毫秒内走得最远的那一段（移速随属性与增益变，不写死）。 */
const SPEED_WINDOW_MS = 200;
const SPEED_PERCENTILE = 0.95;

function decodeMove(buf: Uint8Array, payload: number): MoveFrame {
  let envSeq: number | null = null;
  let moveSeq: number | null = null;
  let angleMdeg: number | null = null;
  for (const [f, , v] of fieldsOf(buf)) {
    if (f === 2 && typeof v === "number") envSeq = v;
    if (f !== payload || typeof v === "number") continue;
    for (const [g, , w] of fieldsOf(v)) {
      if (g === 1 && typeof w === "number") moveSeq = w;
      // MoveIntent.direction = 2（Direction.angle_mdeg = 1；0 度时字段省略）；MoveStop 的 2 是位置，不读。
      if (payload === MOVE_INTENT_FIELD && g === 2 && typeof w !== "number") {
        angleMdeg = 0;
        for (const [h, , x] of fieldsOf(w)) if (h === 1 && typeof x === "number") angleMdeg = x;
      }
    }
  }
  return { kind: payload === MOVE_STOP_FIELD ? "stop" : "intent", envSeq, moveSeq, angleMdeg };
}

/** 采样序列里 from 之后第一次“朝 angle 方向走”（相邻两次位移超过 1 厘米、方向差 20° 内）或“停住”（angle 为 null：相邻两次位移不到 1 厘米）的时刻。 */
function firstHeading(samples: readonly Sample[], from: number, angleMdeg: number | null): number | null {
  const MOVE_M = 0.01;
  const TOL_DEG = 20;
  for (let i = 1; i < samples.length; i += 1) {
    const a = samples[i - 1] as Sample;
    const b = samples[i] as Sample;
    if (b.t < from) continue;
    const dx = b.x - a.x;
    const dy = b.y - a.y;
    const step = Math.hypot(dx, dy);
    if (angleMdeg === null) {
      if (step < MOVE_M) return b.t;
      continue;
    }
    if (step < MOVE_M) continue;
    const deg = (Math.atan2(dy, dx) * 180) / Math.PI;
    const diff = Math.abs(((deg - angleMdeg / 1000 + 540) % 360) - 180);
    if (diff <= TOL_DEG) return b.t;
  }
  return null;
}

interface TurnTiming {
  readonly kind: "turn" | "stop";
  readonly angleMdeg: number | null;
  readonly envSeq: number | null;
  readonly moveSeq: number | null;
  /** 相对 t0 的毫秒：最近一次按键（按下或松开）、甲发出这条移动帧、甲本地预测开始朝新方向走（或停住）、乙第一次看到甲朝新方向走（或停住）。 */
  readonly key: number | null;
  readonly sent: number;
  readonly predicted: number | null;
  readonly seenByYi: number | null;
}

/** 每次换方向（发出的方向与上一条不同，或停后再走）与每次停下：按键→发帧→甲预测→乙看到 的四个时刻。 */
function turnTimings(t0: number, keys: readonly { t: number }[], mine: readonly Sample[], seen: readonly Sample[]): TurnTiming[] {
  const out: TurnTiming[] = [];
  let last: number | null | undefined;
  for (const f of frames) {
    if (f.move === undefined || f.t < t0) continue;
    const angle = f.move.kind === "stop" ? null : f.move.angleMdeg;
    if (f.move.kind === "intent" && angle === null) continue; // 点地移动不在这段诊断里
    if (angle === last) continue; // 同方向的定期重发
    last = angle;
    const key = [...keys].reverse().find((k) => k.t <= f.t);
    const from = key?.t ?? f.t;
    const rel = (t: number | null): number | null => (t === null ? null : t - t0);
    out.push({
      kind: f.move.kind === "stop" ? "stop" : "turn",
      angleMdeg: angle,
      envSeq: f.move.envSeq,
      moveSeq: f.move.moveSeq,
      key: rel(key?.t ?? null),
      sent: f.t - t0,
      predicted: rel(firstHeading(mine, from, angle)),
      seenByYi: rel(firstHeading(seen, from, angle)),
    });
  }
  return out;
}

/** 一组毫秒差的分布：个数、最小、p50、p90、最大。 */
function spread(xs: readonly number[]): string {
  if (xs.length === 0) return "无";
  const v = [...xs].sort((a, b) => a - b);
  const at = (q: number): number => v[Math.min(v.length - 1, Math.floor(q * v.length))] as number;
  return `n=${v.length} 最小 ${v[0]} p50 ${at(0.5)} p90 ${at(0.9)} 最大 ${v[v.length - 1]}`;
}

/** 记下这一页收发的二进制帧：时刻、方向、负载字段号、字节数。 */
function watchFrames(page: Page): Frame[] {
  const frames: Frame[] = [];
  page.on("websocket", (ws) => {
    const rec = (dir: "out" | "in") => (f: { payload: string | Buffer }) => {
      if (typeof f.payload === "string") return;
      const buf = new Uint8Array(f.payload);
      const field = payloadField(buf);
      const move = dir === "out" && (field === MOVE_INTENT_FIELD || field === MOVE_STOP_FIELD) ? decodeMove(buf, field) : undefined;
      const serverTick = dir === "in" ? envelopeTick(buf) : undefined;
      frames.push({ t: Date.now(), dir, field, bytes: f.payload.length, ...(move === undefined ? {} : { move }), ...(serverTick === undefined ? {} : { serverTick }) });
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
let frames: Frame[] = [];
/** 乙收到的帧（看乙这边每条 WorldTickUpdate 的到达时刻与 server_tick）。 */
let yiFrames: Frame[] = [];

test.beforeAll(async ({ browser, request }) => {
  test.setTimeout(240_000);
  jia = await openDevice(browser, "e2e-diag-jia");
  yi = await openDevice(browser, "e2e-diag-yi");
  frames = watchFrames(jia.page);
  yiFrames = watchFrames(yi.page);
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

interface MeasureOptions {
  /** 甲还在场景里（推墙段：没滑出崖的南北端）；第一次为假之后的采样不计入“离乙不超过 30 米”，只在报告里记一笔。 */
  readonly inScene?: (p: Point) => boolean;
}

async function measure(label: string, jiaName: string, act: (t0: number) => Promise<void>, opts: MeasureOptions = {}): Promise<{ fixes: readonly unknown[]; maxResidualM: number }> {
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
  // 纠正与发帧记录的时刻是页面 performance.now()，加 timeOrigin 换成与 t0 同一时基（2026-12-18 后端要贴墙 BLOCKED 的前后几帧）。
  const origin = await jia.page.evaluate(() => performance.timeOrigin);
  const fixes = (await corrections(jia.page)).slice(before).map((c) => (c.t === undefined ? c : { ...c, t: Math.round(origin + c.t - t0) }));
  const sends = (await jia.page.evaluate(() => window.__shjDebug?.sends?.() ?? []))
    .map((s) => ({ ...s, t: Math.round(origin + s.atMs - t0) }))
    .filter((s) => s.t >= 0 && s.t <= tEnd + 1_000 - t0);
  const watcher = await position(yi.page);
  const far = farthestBefore(mine.samples, watcher, opts.inScene ?? (() => true));
  const farthestM = far.inM;
  const seenGaps = gapsOf(seen, t0, tEnd);
  const mineGaps = gapsOf(mine.samples, t0, tEnd);
  console.log(
    `[${label}] 乙站在 ${watcher.x.toFixed(1)},${watcher.y.toFixed(1)}；甲离乙最远 ${farthestM.toFixed(1)} 米` +
      (far.leftAt === null ? "" : `（只算滑出之前；第 ${far.leftAt - t0} 毫秒滑出场景，之后最远 ${(far.afterM ?? 0).toFixed(1)} 米，不计入）`),
  );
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
  // 乙手里最新那条 WorldTickUpdate 已经旧了（晚到）时画面停在旧 tick，偏差随甲走动线性涨、包一到就回落：那是乙这条连接的网络抖动，
  // 不是两边位置分歧（2026-12-18 第 2 跑 tick 20043 晚 132 毫秒，偏差冲到 0.59 米）。陈旧度 = 采样时刻 − 乙已收到的最大 tick 按中位
  // 到达偏移本该到达的时刻：不能用“离上一包到达多久”，晚到的包常成串一起到，到了的仍是旧 tick（同日复跑量出 0.9 米被误算成新鲜）；
  // 偏移基准取中位数，不取最小值，开头几条特别快的包会把基准拉低、把整段都算成陈旧。
  // 只取本段前后的更新：整个会话的到达偏移会随两台机器的时钟漂移慢慢变，拿几分钟前的包算中位数会把本段整体算偏。
  const tickArrivals = yiFrames
    .filter((f) => f.field === WORLD_TICK_UPDATE_FIELD && f.serverTick !== undefined && f.t >= t0 - STALE_CONTEXT_MS && f.t <= tEnd + 1_000 + STALE_CONTEXT_MS)
    .map((f) => ({ t: f.t, tick: f.serverTick as number }));
  const offsets = tickArrivals.map((a) => a.t - a.tick * TICK_MS).sort((a, b) => a - b);
  const medianOffset = offsets[Math.floor(offsets.length / 2)] ?? 0;
  const staleMsAt = (t: number): number | null => {
    let newest: number | null = null;
    for (const a of tickArrivals) if (a.t + YI_APPLY_MS <= t && (newest === null || a.tick > newest)) newest = a.tick;
    if (newest === null) return null;
    // 基准同样往后挪 YI_APPLY_MS：正常情况下一条更新是“中位到达 + 画进去”那一刻开始显示，陈旧度仍在 0–50 毫秒。
    const stale = t - (newest * TICK_MS + medianOffset + YI_APPLY_MS);
    return stale > YI_STALE_MS ? stale : null;
  };
  const speedMps = topSpeedMps(mine.samples);
  const raw = seen
    .map((s): Residual | null => {
      const m = seenAt(mine.samples, s.t - best.d);
      if (m === null) return null;
      const errM = Math.round(Math.hypot(m.x - s.x, m.y - s.y) * 100) / 100;
      const staleMs = staleMsAt(s.t);
      return staleMs === null ? { t: s.t - t0, errM } : { t: s.t - t0, errM, staleMs, allowM: Math.round((STALE_BASE_M + (speedMps * (staleMs - TICK_MS)) / 1000) * 100) / 100 };
    })
    .filter((r): r is Residual => r !== null);
  const residual = markJitter(raw, JITTER_RULE);
  const { maxResidualM, staleShare, staleOver, jitterCount, jitterShare, jitterOver } = classify(residual, STALE_BASE_M);
  const waiting = residual.filter((r) => r.staleMs !== undefined);
  console.log(
    `[${label}] 乙等迟到更新的采样 ${waiting.length}/${residual.length}（${(staleShare * 100).toFixed(1)}%，上限 ${STALE_MAX_SHARE * 100}%），甲移速 ${speedMps.toFixed(2)} 米/秒；` +
      `超出“0.5 米 + 移速 × 超出 50 毫秒的陈旧时间”的 ${staleOver.length} 个${staleOver.slice(0, 6).map((r) => ` ${r.t}ms ${r.errM}>${r.allowM}`).join("")}`,
  );
  expect.soft(staleShare, `网络抖动：乙等迟到更新的采样占 ${(staleShare * 100).toFixed(1)}%，超过 ${STALE_MAX_SHARE * 100}%（这是网络问题，不是位置分歧）`).toBeLessThanOrEqual(STALE_MAX_SHARE);
  // 陈旧占比超过上限的段是网络抖动段（总指挥 2026-12-18 选 2）：包成串连续晚到时 0.5 米底数扛不住，“超出可解释范围”只报告不断言。
  const jitterSegment = staleShare > STALE_MAX_SHARE;
  const worstOver = (rs: readonly Residual[]): string => rs.reduce((m, r) => Math.max(m, r.errM - (r.allowM ?? STALE_BASE_M)), 0).toFixed(2);
  console.log(
    `[${label}] 抖动采样（以它为中心 ${JITTER_RULE.windowMs} 毫秒窗口里陈旧占比超过 ${JITTER_RULE.maxShare * 100}%）${jitterCount} 个，占 ${(jitterShare * 100).toFixed(1)}%；` +
      `其中超出可解释范围 ${jitterOver.length} 个、最大超出 ${worstOver(jitterOver)} 米（只报告、不断言，也不计入偏差上限）`,
  );
  if (jitterSegment) {
    console.log(`[${label}] 网络抖动段：超出可解释范围的采样 ${staleOver.length} 个，最大超出 ${worstOver(staleOver)} 米（只报告、不断言）`);
  } else {
    expect.soft(staleOver, "乙等迟到更新时的偏差超出包晚到能解释的范围（0.5 米 + 移速 × 超出 50 毫秒的陈旧时间）").toEqual([]);
  }
  const moveOut = frames.filter((f) => f.dir === "out").map((f) => f.t);
  const gaps = moveOut.slice(1).map((t, i) => t - (moveOut[i] as number));
  console.log(`[${label}] 乙所见相对甲预测的时差约 ${best.d} 毫秒（负值为乙领先）；扣掉后平均偏差 ${best.meanM.toFixed(2)} 米，最大 ${maxResidualM.toFixed(2)} 米`);
  console.log(`[${label}] 甲发出帧 ${moveOut.length} 条，间隔 p50 ${[...gaps].sort((a, b) => a - b)[Math.floor(gaps.length / 2)] ?? "-"} 毫秒，最短 ${Math.min(...gaps)} 毫秒`);
  const turns = turnTimings(t0, mine.keys, mine.samples, seen);
  const diffs = (pick: (x: TurnTiming) => number | null): number[] => turns.map(pick).filter((x): x is number => x !== null);
  console.log(`[${label}] 换向与停下 ${turns.length} 次（毫秒）：按键→发帧 ${spread(diffs((x) => (x.key === null ? null : x.sent - x.key)))}；` +
    `按键→甲预测 ${spread(diffs((x) => (x.key === null || x.predicted === null ? null : x.predicted - x.key)))}；` +
    `按键→乙看到 ${spread(diffs((x) => (x.key === null || x.seenByYi === null ? null : x.seenByYi - x.key)))}；` +
    `发帧→乙看到 ${spread(diffs((x) => (x.seenByYi === null ? null : x.seenByYi - x.sent)))}；` +
    `乙看到−甲预测（负值乙先）${spread(diffs((x) => (x.seenByYi === null || x.predicted === null ? null : x.seenByYi - x.predicted)))}`);
  // 甲的预测丢时：本地帧间隔超过 maxStepMs 的部分不推进（predictor.ts），之后一直落后服务端，直到停下由服务端采纳上报位置才对齐。
  const stalls = mine.samples.slice(1).map((b, i) => ({ t: (mine.samples[i] as Sample).t - t0, dt: b.t - (mine.samples[i] as Sample).t })).filter((x) => x.dt > PREDICT_MAX_STEP_MS);
  const lostMs = stalls.reduce((a, x) => a + x.dt - PREDICT_MAX_STEP_MS, 0);
  console.log(`[${label}] 甲帧间隔超过 ${PREDICT_MAX_STEP_MS} 毫秒 ${stalls.length} 次、预测共丢 ${lostMs} 毫秒：${stalls.map((x) => `${x.t}ms+${x.dt}`).join(" ") || "无"}`);
  // 乙收 WorldTickUpdate：到达时刻 − tick×50 毫秒 即乙这条更新的时钟偏移样本（store/clock.ts 的 observe 用的同一个量），看它跳不跳。
  const ups = yiFrames.filter((f) => f.field === WORLD_TICK_UPDATE_FIELD && f.serverTick !== undefined && f.t >= t0 && f.t <= tEnd);
  const offs = ups.map((f) => f.t - (f.serverTick as number) * TICK_MS);
  const base = offs.length === 0 ? 0 : Math.min(...offs);
  const rel = offs.map((o) => o - base);
  const jumps = rel.slice(1).map((o, i) => ({ t: (ups[i + 1] as Frame).t - t0, d: o - (rel[i] as number) })).filter((x) => Math.abs(x.d) >= 40);
  const gapsIn = ups.slice(1).map((f, i) => f.t - (ups[i] as Frame).t);
  console.log(`[${label}] 乙收更新 ${ups.length} 条，到达间隔 ${spread(gapsIn)}；时钟偏移样本（相对最小值）${spread(rel)}；相邻跳 40 毫秒以上 ${jumps.length} 次：${jumps.slice(0, 20).map((x) => `${x.t}ms${x.d > 0 ? "+" : ""}${x.d}`).join(" ") || "无"}`);
  const yiUpdates = ups.map((f, i) => ({ t: f.t - t0, tick: f.serverTick, offsetMs: rel[i] }));
  const report = { label, t0, jiaName, watcher, farthestM, seenGaps, mineGaps, lagMs: best.d, lagMaxMs: LAG_MAX_MS, turns, stalls, lostMs, yiUpdates, observerDelayMs: best.d, residual, staleShare, staleOver, jitterSegment: staleShare > STALE_MAX_SHARE, jitterCount, jitterShare, jitterOver, farthestAfterM: far.afterM, leftSceneAt: far.leftAt === null ? null : far.leftAt - t0, speedMps, corrections: fixes, sends, rows, keys: mine.keys.map((k) => ({ ...k, t: k.t - t0 })), frames: frames.map((f) => ({ ...f, t: f.t - t0 })) };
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
  let pastEnd: readonly Pos[] | null = null;
  const { fixes, maxResidualM } = await measure("wall", await jiaNameOf(), async (t0) => {
    for (let i = 0; Date.now() < t0 + WALK_MS; i += 1) {
      const seg = WALL_PUSH[i % WALL_PUSH.length] as (typeof WALL_PUSH)[number];
      await holdKeys(jia.page, seg.keys, seg.ms);
      const at = await position(jia.page);
      if (at.y < CLIFF_SOUTH_END_Y || at.y > CLIFF_NORTH_END_Y) {
        const south = at.y < CLIFF_SOUTH_END_Y;
        pastEnd = south ? SOUTH_CORNER_RETURN : NORTH_CORNER_RETURN;
        console.log(`[wall] 第 ${Date.now() - t0} 毫秒贴墙滑出${south ? "南" : "北"}角到 ${at.x.toFixed(2)},${at.y.toFixed(2)}，合法结束推墙段`);
        break;
      }
    }
  }, { inScene: (q) => q.y >= CLIFF_SOUTH_END_Y && q.y <= CLIFF_NORTH_END_Y });
  const p = await position(jia.page);
  console.log(`[wall] 结束位置 ${p.x.toFixed(2)},${p.y.toFixed(2)}；西崖东边此处 x=${cliffEdgeX(p.y).toFixed(2)}`);
  for (const q of pastEnd ?? []) await walkLine(jia.page, q, { arriveM: 2 });
  expect.soft(fixes, "斜推墙 20 秒没有位置纠正").toEqual([]);
  expect.soft(maxResidualM, "扣掉乙的显示延迟后偏差不超过 0.5 米").toBeLessThanOrEqual(0.5);
  await walkTo(jia.page, SPAWN, { arriveM: 2 });
  await walkTo(yi.page, SPAWN, { arriveM: 2 });
});
