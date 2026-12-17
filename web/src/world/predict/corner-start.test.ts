// 起点贴着两块阻挡的夹角（总指挥 2026-12-17，甲在 town01 (102.002, 28.802) 登录后 60 秒走不动）：
// 西边 2 毫米是 pfill_sh_house25 的东边（x=102.000），南边 1.6 毫米是 blk_sh_2 的斜上沿。
// 往西、往南（甲的 WASD 朝 (24,25) 是西偏南）本来就走不动；往东、往北与点地离开必须走得动。
import { describe, expect, it } from "vitest";
import { buildNavGrid } from "../movement/navgrid";
import protoConfig from "../data/proto-config.json";
import { parseBakedMap } from "./bake-map";
import type { BakedMap, Edge } from "./bake-types";
import config from "./predict-config.json";
import { verifyPath, whiteboxFromBake } from "./nav-source";
import { simplifyPath } from "./path-simplify";
import { createPredictor } from "./predictor";
import { readSampleJson } from "./testing";
import type { PredictConfig } from "./types";

/** town01 D18 烘焙（49b6c5cf）里夹角附近的三块阻挡，原样抄边表（毫米）。 */
const POLYS: Record<string, readonly (readonly [number, number])[]> = {
  blk_sh_2: [[88000, 6000], [120000, 6000], [108000, 30000], [88000, 26000]],
  pfill_sh_house25: [[94000, 27000], [102000, 27000], [102000, 30600], [94000, 30600]],
  "prop:sh_house_25": [[94000, 30500], [102000, 30500], [102000, 37500], [94000, 37500]],
};

function cornerMap(): BakedMap {
  const sample = parseBakedMap(readSampleJson("expected.bake.json"));
  const blockers = Object.entries(POLYS).map(([id, pts]) => {
    const edges: Edge[] = pts.map((a, i) => {
      const b = pts[(i + 1) % pts.length] ?? a;
      return [a[0], a[1], b[0], b[1]];
    });
    const xs = pts.map((p) => p[0]);
    const ys = pts.map((p) => p[1]);
    return { id, minX: Math.min(...xs), minY: Math.min(...ys), maxX: Math.max(...xs), maxY: Math.max(...ys), edges };
  });
  return { ...sample, mapId: "town01", widthMm: 160_000, heightMm: 160_000, blockers };
}

const START = { xMm: 102_002, yMm: 28_802 };
const map = cornerMap();

function walk(dx: number, dy: number, ms = 1000): { xMm: number; yMm: number } {
  const cfg: PredictConfig = config;
  const p = createPredictor({ map, config: cfg, correctionThresholdMm: () => 1000, send: () => undefined });
  p.reset(START, 0);
  p.setSpeed(4500);
  p.apply({ kind: "direction", dx, dy }, 0);
  for (let t = 50; t <= ms; t += 50) p.tick(50, t);
  return p.view(ms).position;
}

const moved = (to: { xMm: number; yMm: number }): number => Math.hypot(to.xMm - START.xMm, to.yMm - START.yMm);

describe("起点贴着阻挡夹角（town01 102.002, 28.802）", () => {
  it("WASD 往东、往北、往东北都走得开（1 秒至少 3 米）", () => {
    for (const [dx, dy] of [[1, 0], [0, 1], [1, 1], [1, -0.2]] as const) expect(moved(walk(dx, dy)), `方向 ${dx},${dy}`).toBeGreaterThan(3000);
  });

  it("往西偏南（甲朝 24,25 的方向）被夹角挡住，不穿墙", () => {
    const to = walk(-1, -0.05);
    expect(to.xMm).toBeGreaterThanOrEqual(102_000);
  });

  it("点地离开：寻路找得到路，拉直后整数边表复核通过", () => {
    const nav = buildNavGrid(whiteboxFromBake(map, START), protoConfig.pathing.cellSizeM);
    for (const target of [{ x: 110, y: 36 }, { x: 104, y: 40 }, { x: 90, y: 40 }]) {
      const path = nav.findPath({ x: START.xMm / 1000, y: START.yMm / 1000 }, target);
      expect(path, `到 ${target.x},${target.y}`).not.toBeNull();
      const raw = (path ?? []).map((q) => ({ xMm: Math.round(q.x * 1000), yMm: Math.round(q.y * 1000) }));
      const wps = simplifyPath(map, START, raw, config.collinearEpsMm);
      expect(verifyPath(map, START, wps), `到 ${target.x},${target.y} 的路径复核`).toBe(true);
    }
  });
});
