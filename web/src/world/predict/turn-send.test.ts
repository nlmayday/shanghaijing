// 换向与停步当帧发出（总指挥 2026-12-18，后端查出“乙领先”的根因）：原先换向也要等发包闸门 minSendGapMs，
// 本地却立刻按新方向走，帧发出时上报点已沿新方向多走了 g；服务端把上报点当转向点、再按回溯补走，g 被算两遍
// （90° 转向多领先约 g，掉头约 2g）。现在换向、起步、停步不过闸门，只守 minTurnGapMs 与本地发送窗口（任意 1 秒 15 条，在网关桶之内）；
// 被挡住时本地照服务端最后听到的状态走（旧方向或不动），发出那一刻从当前位置起新方向，上报点就是真正的转向点。
import { readFileSync } from "node:fs";
import { fileURLToPath } from "node:url";
import { describe, expect, it } from "vitest";
import { parseBakedMap } from "./bake-map";
import config from "./predict-config.json";
import { createPredictor } from "./predictor";
import { readSampleJson } from "./testing";
import type { OutgoingMove, PredictConfig } from "./types";

const map = parseBakedMap(readSampleJson("expected.bake.json"));
const cfg: PredictConfig = config;
const SPEED = 4500;
const STEP = 10;

function setup(start = { xMm: 1000, yMm: 7000 }) {
  const sent: { at: number; m: OutgoingMove }[] = [];
  let now = 0;
  const p = createPredictor({ map, config: cfg, correctionThresholdMm: () => 1000, send: (m) => sent.push({ at: now, m }) });
  p.reset(start, 0);
  p.setSpeed(SPEED);
  const tickTo = (to: number): void => {
    while (now < to) {
      now += STEP;
      p.tick(STEP, now);
    }
  };
  return { p, sent, tickTo, now: () => now };
}

/** 每 STEP 毫秒正东推进的微米数（4500 毫米/秒 × 10 毫秒）；正东单位向量是精确整数，腿上位置就是起点加整步。 */
const EAST_STEP_MM = (SPEED * STEP) / 1000;

describe("换向与停步当帧发出", () => {
  it("正常换向当帧发出：上报点是按键时的位置，不先沿新方向走", () => {
    const { p, sent, tickTo } = setup();
    p.apply({ kind: "direction", dx: 1, dy: 0 }, 0);
    tickTo(50); // 第一帧 t=10 发出，之后东走 4 步
    const at = p.view(50).position;
    p.apply({ kind: "direction", dx: 0, dy: 1 }, 50);
    tickTo(60); // 离上一条 50 毫秒：超过 minTurnGapMs，不到旧闸门 minSendGapMs
    const turn = sent[sent.length - 1];
    expect(turn?.at, "换向在下一帧就发，不等 minSendGapMs").toBe(60);
    expect(turn?.m).toMatchObject({ kind: "direction", angleMdeg: 90_000, reported: at });
  });

  it("间隔不够被挡住：发出之前按旧方向走，上报点等于发帧时沿旧方向走到的位置（腿上逐位一致）", () => {
    const { p, sent, tickTo } = setup();
    p.apply({ kind: "direction", dx: 1, dy: 0 }, 0);
    tickTo(10); // t=10 发出东
    p.apply({ kind: "direction", dx: 0, dy: 1 }, 10);
    tickTo(cfg.minTurnGapMs + 10);
    const turn = sent.find((s) => s.m.kind === "direction" && s.m.angleMdeg === 90_000);
    expect(turn?.at, "离上一条满 minTurnGapMs 才发").toBe(cfg.minTurnGapMs + 10);
    // t=20…t=40 的每一帧都还按东走（帧发出前先推进，发出那帧先发再走新方向）：上报点在东线上、走了 (发帧时刻−10)/10 步。
    const steps = (cfg.minTurnGapMs + 10 - 10) / STEP;
    expect(turn?.m).toMatchObject({ reported: { xMm: 1000 + EAST_STEP_MM * (steps + 1) - EAST_STEP_MM, yMm: 7000 } });
    const reported = (turn?.m as { reported: { xMm: number; yMm: number } }).reported;
    tickTo(cfg.minTurnGapMs + 10 + 100);
    expect(p.view(cfg.minTurnGapMs + 110).position.xMm, "之后从上报点往北走，x 不再变").toBe(reported.xMm);
  });

  it("从站着起步当帧发出，发出之前不动：上报点就是起步点", () => {
    const { p, sent, tickTo } = setup();
    p.apply({ kind: "direction", dx: 1, dy: 0 }, 0);
    p.apply({ kind: "stop" }, 0);
    tickTo(500);
    p.apply({ kind: "direction", dx: 0, dy: 1 }, 500);
    tickTo(510);
    expect(sent[sent.length - 1]?.m).toMatchObject({ kind: "direction", angleMdeg: 90_000, reported: { xMm: 1000, yMm: 7000 } });
  });
});

/** 网关 MOVE 桶（data/config/govern/anti_cheat_rules.yaml），客户端本地桶必须严格在它之内。 */
function gatewayMoveBucket(): { rate: number; burst: number } {
  const yaml = readFileSync(fileURLToPath(new URL("../../../../data/config/govern/anti_cheat_rules.yaml", import.meta.url)), "utf8");
  const m = /\{\s*command_class:\s*MOVE,\s*rate_per_s:\s*(\d+),\s*burst:\s*(\d+)/u.exec(yaml);
  if (m === null) throw new Error("anti_cheat_rules.yaml 里找不到 MOVE 限流桶");
  return { rate: Number(m[1]), burst: Number(m[2]) };
}

/** 照网关的令牌桶回放发帧时刻，返回会被丢掉的帧数。 */
function gatewayDrops(times: readonly number[], rate: number, burst: number): number {
  let tokens = burst;
  let last = 0;
  let drops = 0;
  for (const t of times) {
    tokens = Math.min(burst, tokens + ((t - last) * rate) / 1000);
    last = t;
    if (tokens >= 1) tokens -= 1;
    else drops += 1;
  }
  return drops;
}

describe("本地发送限额（网关每秒 20、突发 30，超出静默丢弃，60 秒丢 100 次断线）", () => {
  it("本地发送窗口严格在网关 MOVE 桶之内（同一来源核对）：每秒条数低于补充速度，留余量给网络抖动时的集中到达", () => {
    const gw = gatewayMoveBucket();
    expect((cfg.sendWindowMax * 1000) / cfg.sendWindowMs).toBeLessThan(gw.rate);
    expect(cfg.sendWindowMax).toBeLessThanOrEqual(gw.burst);
    expect(cfg.minTurnGapMs).toBeGreaterThan(0);
  });

  it("连续乱按 10 秒（每 10–40 毫秒换向或停步）：任意 1 秒不超过 sendWindowMax 条，照网关桶回放一帧不丢，同类帧间隔不小于 minTurnGapMs", () => {
    const { p, sent, tickTo } = setup({ xMm: 60_000, yMm: 60_000 });
    let seed = 7;
    const rnd = (): number => {
      seed = (seed * 1_103_515_245 + 12_345) % 2_147_483_648;
      return seed / 2_147_483_648;
    };
    const dirs: readonly [number, number][] = [[1, 0], [0, 1], [-1, 0], [0, -1], [1, 1], [-1, 1], [-1, -1], [1, -1]];
    for (let t = 0; t < 10_000; ) {
      const r = rnd();
      if (r < 0.15) p.apply({ kind: "stop" }, t);
      else {
        const [dx, dy] = dirs[Math.floor(rnd() * dirs.length)] as [number, number];
        p.apply({ kind: "direction", dx, dy }, t);
      }
      t += 10 + Math.floor(rnd() * 4) * 10;
      tickTo(t);
    }
    const times = sent.map((s) => s.at);
    const inWindow = times.map((t, i) => times.slice(i).filter((u) => u - t < cfg.sendWindowMs).length);
    expect(Math.max(...inWindow), "任意 sendWindowMs 内不超过 sendWindowMax 条").toBeLessThanOrEqual(cfg.sendWindowMax);
    const gw = gatewayMoveBucket();
    expect(gatewayDrops(times, gw.rate, gw.burst), "照网关 MOVE 桶回放一帧不丢").toBe(0);
    const gaps = times.slice(1).map((t, i) => t - (times[i] as number));
    expect(Math.min(...gaps)).toBeGreaterThanOrEqual(cfg.minTurnGapMs);
    expect(times.length, "乱按时确实频繁发帧（不是一直不发）").toBeGreaterThan((cfg.sendWindowMax * 5 * 1000) / cfg.sendWindowMs / 2);
  });
});
