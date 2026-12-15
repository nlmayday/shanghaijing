// 移动意图的发包频率（P1-C14 第 6 步回拉，A 线他方请求 2026-12-02）：网关 MOVE 令牌桶每秒 20、突发 30，超出静默丢弃，
// 被丢的起步、换向、停步让权威位置分叉并触发 DRIFT 纠正。客户端任意 1 秒内发出的移动消息不超过 15 条（给网关留余量）。
import { describe, expect, it } from "vitest";
import { parseBakedMap } from "./bake-map";
import config from "./predict-config.json";
import { createPredictor } from "./predictor";
import { readSampleJson } from "./testing";
import type { MoveCommand, OutgoingMove, PredictConfig } from "./types";

const map = parseBakedMap(readSampleJson("expected.bake.json"));
const cfg: PredictConfig = config;
const FRAME_MS = 1000 / 60;
const MAX_PER_SECOND = 15;
const WINDOW_MS = 1000;

function rig() {
  const sent: { at: number; m: OutgoingMove }[] = [];
  let now = 0;
  const p = createPredictor({ map, config: cfg, correctionThresholdMm: () => 1000, send: (m) => sent.push({ at: now, m }) });
  p.reset({ xMm: 4000, yMm: 7000 }, 0);
  p.setSpeed(4500);
  const frame = (inputs: readonly MoveCommand[] = []): void => {
    now += FRAME_MS;
    for (const c of inputs) p.apply(c, now);
    p.tick(FRAME_MS, now);
  };
  const frames = (ms: number): void => {
    for (let t = 0; t < ms; t += FRAME_MS) frame();
  };
  return { p, sent, frame, frames, now: () => now };
}

const maxInAnyWindow = (times: readonly number[]): number => {
  let best = 0;
  let lo = 0;
  for (let hi = 0; hi < times.length; hi++) {
    while ((times[hi] ?? 0) - (times[lo] ?? 0) >= WINDOW_MS) lo++;
    best = Math.max(best, hi - lo + 1);
  }
  return best;
};

const LEFT: MoveCommand = { kind: "direction", dx: -1, dy: 0 };
const LEFT_UP: MoveCommand = { kind: "direction", dx: -1, dy: 1 };
const UP: MoveCommand = { kind: "direction", dx: 0, dy: 1 };
const STOP: MoveCommand = { kind: "stop" };

describe("移动意图发包频率（不超过网关 MOVE 限流）", () => {
  it("e2e 节奏（每 300 毫秒一轮：按 A、按 W、松 A、松 W，各在不同帧）走 20 秒：任意 1 秒不超过 15 条", () => {
    const { sent, frame, frames } = rig();
    for (let t = 0; t < 20_000; t += 340) {
      frame([LEFT]);
      frame([LEFT_UP]);
      frames(300);
      frame([UP]);
      frame([STOP]);
    }
    expect(maxInAnyWindow(sent.map((s) => s.at))).toBeLessThanOrEqual(MAX_PER_SECOND);
  });

  it("同一帧里的多次按键变化合成一条，按本帧最终方向发", () => {
    const { sent, frame, frames } = rig();
    frame([LEFT]);
    frames(500);
    const before = sent.length;
    frame([LEFT_UP, UP]);
    frames(cfg.minSendGapMs);
    const changed = sent.slice(before).filter((s) => s.m.kind === "direction");
    expect(changed[0]?.m).toMatchObject({ kind: "direction", angleMdeg: 90_000 });
    // 同帧松开两键：只发一条停步。
    frames(500);
    const mid = sent.length;
    frame([LEFT, STOP]);
    frames(500);
    expect(sent.slice(mid).map((s) => s.m.kind)).toEqual(["stop"]);
  });

  it("连续乱按（每帧换方向）5 秒：任意 1 秒不超过 15 条，最终状态一定发出", () => {
    const { sent, frame, frames } = rig();
    const dirs = [LEFT, LEFT_UP, UP];
    for (let i = 0; i < 300; i++) frame([dirs[i % dirs.length] as MoveCommand]);
    frame([STOP]);
    frames(cfg.minSendGapMs * 2);
    expect(maxInAnyWindow(sent.map((s) => s.at))).toBeLessThanOrEqual(MAX_PER_SECOND);
    expect(sent[sent.length - 1]?.m.kind).toBe("stop");
  });

  it("立即发（失焦停步）：闸门允许就马上发，不等下一帧；闸门未到返回还要等的毫秒数", () => {
    const { p, sent, frame, frames, now } = rig();
    frame([LEFT]);
    frames(500);
    p.apply(STOP, now());
    expect(p.flushNow(now())).toBe(0);
    expect(sent.at(-1)?.m.kind).toBe("stop");
    // 刚发过：再起步、再停，闸门未到。
    p.apply(LEFT, now());
    p.flushNow(now());
    p.apply(STOP, now() + 10);
    const wait = p.flushNow(now() + 10);
    expect(wait).toBeGreaterThan(0);
    expect(wait).toBeLessThanOrEqual(cfg.minSendGapMs);
    expect(p.flushNow(now() + 10 + wait)).toBe(0);
    expect(sent.at(-1)?.m.kind).toBe("stop");
  });

  it("按住鼠标走（每 120 毫秒换一次目标点）：任意 1 秒不超过 15 条", () => {
    const { p, sent, frame, now } = rig();
    for (let i = 0; i < 100; i++) {
      p.apply({ kind: "path", waypoints: [{ xMm: 4000 + (i % 2) * 500, yMm: 7000 + 3000 }] }, now());
      for (let t = 0; t < 120; t += FRAME_MS) frame();
    }
    expect(maxInAnyWindow(sent.map((s) => s.at))).toBeLessThanOrEqual(MAX_PER_SECOND);
  });

  it("点地走（只点一次）：移动中每 reportIntervalMs 重发一次路径上报，终点不变，上报位置往前走（2026-12-15 走路卡顿：服务端位移预算 1.1 秒封顶）", () => {
    const { p, sent, frame, now } = rig();
    p.setSpeed(1500);
    const goal = { xMm: 4000, yMm: 10000 };
    p.apply({ kind: "path", waypoints: [goal] }, now());
    for (let t = 0; t < 1800; t += FRAME_MS) frame();
    const paths = sent.filter((s) => s.m.kind === "path");
    expect(paths.length).toBeGreaterThanOrEqual(8);
    const gaps = paths.slice(1).map((s, i) => s.at - (paths[i]?.at ?? 0));
    expect(Math.max(...gaps)).toBeLessThanOrEqual(cfg.reportIntervalMs + FRAME_MS);
    for (const s of paths) {
      if (s.m.kind !== "path") continue;
      expect(s.m.waypoints[s.m.waypoints.length - 1]).toEqual(goal);
    }
    const ys = paths.map((s) => (s.m.kind === "path" ? s.m.reported.yMm : 0));
    expect(ys[ys.length - 1]).toBeGreaterThan(ys[0] ?? 0);
  });
});
