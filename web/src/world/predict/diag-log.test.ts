// 贴墙 BLOCKED 排查的诊断读数（后端 2026-12-18 要）：只记录，不改行为。
import { describe, expect, it } from "vitest";
import { CorrectionReason } from "../../gen/shj/v1/world_pb";
import { createDebugProbe } from "../debug-probe";
import { parseBakedMap } from "./bake-map";
import config from "./predict-config.json";
import { createPredictor } from "./predictor";
import { readSampleJson } from "./testing";
import type { PredictConfig } from "./types";

const map = parseBakedMap(readSampleJson("expected.bake.json"));
const cfg: PredictConfig = config;

function rig() {
  const p = createPredictor({ map, config: cfg, correctionThresholdMm: () => 1000, send: () => undefined });
  p.reset({ xMm: 1000, yMm: 7000 }, 0);
  p.setSpeed(4500);
  return p;
}

describe("诊断读数", () => {
  it("纠正记录带服务端位置、朝向、最后确认序号与本地时刻", () => {
    const p = rig();
    p.onCorrection({ position: { xMm: 1234, yMm: 5678 }, facingMdeg: 90_000, reason: CorrectionReason.BLOCKED, lastAcceptedSeq: 7, tick: 42 }, 1500);
    expect(p.corrections()[0]).toMatchObject({ tick: 42, lastAcceptedSeq: 7, position: { xMm: 1234, yMm: 5678 }, facingMdeg: 90_000, atMs: 1500 });
  });

  it("每次发帧记下发出时刻、序号、上报点、方向，以及当时未取整的微米位置和腿（起点整毫米、角度、已走微米）", () => {
    const p = rig();
    p.apply({ kind: "direction", dx: 1, dy: 0 }, 0);
    for (let t = 10; t <= 50; t += 10) p.tick(10, t);
    p.apply({ kind: "stop" }, 50);
    p.tick(10, 60);
    const log = p.sends();
    expect(log[0]).toMatchObject({ atMs: 10, seq: 1, kind: "direction", angleMdeg: 0, reported: { xMm: 1000, yMm: 7000 }, posUm: { x: 1_000_000, y: 7_000_000 }, leg: null });
    const stop = log[log.length - 1];
    expect(stop).toMatchObject({ atMs: 60, kind: "stop", facingMdeg: 0, reported: { xMm: 1225, yMm: 7000 }, posUm: { x: 1_225_000, y: 7_000_000 } });
    expect(stop?.leg).toMatchObject({ startMm: { x: 1000, y: 7000 }, angleMdeg: 0, distUm: 225_000 });
  });

  it("调试对象把纠正的服务端位置换成米、把发帧记录原样给出", () => {
    const probe = createDebugProbe({
      self: () => null,
      entities: () => new Map(),
      net: () => "ok",
      corrections: () => [{ tick: 5, reason: CorrectionReason.BLOCKED, errorMm: 150, action: "snap", lastAcceptedSeq: 3, position: { xMm: 18_900, yMm: 79_400 }, facingMdeg: 180_000, atMs: 900 }],
      sends: () => [{ atMs: 1, seq: 1, kind: "stop", reported: { xMm: 1, yMm: 2 }, facingMdeg: 0, posUm: { x: 1000, y: 2000 }, leg: null }],
    });
    expect(probe.corrections()[0]).toMatchObject({ reason: "BLOCKED", errorM: 0.15, x: 18.9, y: 79.4, facingMdeg: 180_000, lastAcceptedSeq: 3, t: 900 });
    expect(probe.sends()).toHaveLength(1);
  });
});
