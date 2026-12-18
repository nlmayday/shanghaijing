// 腿在地图上推进（world/move slide 的客户端对应）：取墙边的近邻筛选不改变结果；西崖缓斜墙上长推不停、不进墙。
import { describe, expect, it } from "vitest";
import { parseBakedMap } from "./bake-map";
import type { BakedMap, Edge } from "./bake-types";
import { advanceLeg, legPosUM, startLeg, type Leg } from "./leg";
import { slide } from "./slide";
import { readSampleJson } from "./testing";

const sample = parseBakedMap(readSampleJson("expected.bake.json"));
const ADV_UM = 225_000; // 4500 毫米/秒 × 50 毫秒

function polyMap(points: readonly (readonly [number, number])[], sizeMm: number): BakedMap {
  const edges: Edge[] = points.map((a, i) => {
    const b = points[(i + 1) % points.length] ?? a;
    return [a[0], a[1], b[0], b[1]];
  });
  const xs = points.map((p) => p[0]);
  const ys = points.map((p) => p[1]);
  const blocker = { id: "blk", minX: Math.min(...xs), minY: Math.min(...ys), maxX: Math.max(...xs), maxY: Math.max(...ys), edges };
  return { ...sample, widthMm: sizeMm, heightMm: sizeMm, blockers: [blocker] };
}

describe("腿在地图上推进", () => {
  it("近邻取边与全部边结果相同（样例地图，8 个方向各走 400 帧）", () => {
    const all: Edge[] = sample.blockers.flatMap((b) => [...b.edges]);
    const size = { x: sample.widthMm, y: sample.heightMm };
    let blocked = 0;
    for (const angle of [0, 33_000, 45_000, 135_000, 170_000, 200_000, 260_000, 300_000]) {
      let leg: Leg = startLeg({ x: 10_000, y: 11_000 }, angle);
      for (let i = 0; i < 400; i += 1) {
        const from = legPosUM(leg, leg.dist);
        const step = advanceLeg(sample, leg, ADV_UM);
        expect(step.posUM, `角度 ${angle} 第 ${i} 帧`).toEqual(slide(from, legPosUM(leg, leg.dist + ADV_UM), size, all));
        if (step.leg === null) {
          blocked += 1;
          break;
        }
        leg = step.leg;
      }
    }
    expect(blocked, "至少有方向走进内角或正撞而停").toBeGreaterThan(0);
  });

  it("w01 西崖东面（缓斜墙）朝西南长推 200 帧：一直沿墙往南走，不停、不进墙", () => {
    const map = polyMap([[6000, 60_000], [18_000, 62_000], [20_000, 100_000], [6000, 104_000]], 220_000);
    let leg: Leg | null = startLeg({ x: 21_000, y: 96_000 }, 225_000);
    let lastY = Number.POSITIVE_INFINITY;
    for (let i = 0; i < 200; i += 1) {
      if (leg === null) throw new Error(`第 ${i} 帧前被挡住`);
      const step = advanceLeg(map, leg, ADV_UM);
      expect(step.posUM.y).toBeLessThan(lastY);
      // 东面边 (18000,62000)→(20000,100000)：外侧在边的右边（叉积为负）。
      const cross = 2000 * (step.posUM.y - 62_000_000) - 38_000 * (step.posUM.x - 18_000_000);
      expect(cross).toBeLessThan(0);
      lastY = step.posUM.y;
      leg = step.leg;
    }
  });
});

// w01 西崖 blk_qh_1 真实轮廓（毫米，data/maps/w01/map.yaml），与服务端 move/wallvertex_test.go 同一组点。
// 复现（diag-drift，build a08f5439）：沿东面往西南滑、过内折点 (18.9, 79.4) 米时，直线步长的外框够不着下一段墙，
// 贴墙滑看不到它就进了崖（服务端 bcb5bc65 同一毛病）。查墙范围要以起点为中心、半边长 |dx|+|dy|。
const CLIFF: readonly (readonly [number, number])[] = [
  [7700, 59700], [10700, 60000], [13300, 62100], [16300, 62300], [18700, 63600], [19000, 66700], [19200, 69900], [18600, 73100], [18800, 76300],
  [18900, 79400], [19900, 82500], [20000, 85700], [19400, 88900], [19600, 92100], [19700, 95200], [20800, 98400], [18600, 100800], [15900, 101700],
  [12900, 101800], [9900, 101600], [7600, 103900], [5500, 102400], [4600, 99300], [5700, 96100], [6900, 93000], [6100, 89800], [6000, 86700],
  [4300, 83600], [5800, 80400], [6100, 77300], [6900, 74200], [6300, 71000], [4700, 67900], [5600, 64700], [5500, 61600],
];

/** 点（微米）是否在多边形（毫米）里或边上（射线法；边上按在里算，和 geom.InsideOrOn 一致取保守）。 */
function insideOrOnUM(poly: readonly (readonly [number, number])[], p: { x: number; y: number }): boolean {
  let c = false;
  for (let i = 0; i < poly.length; i += 1) {
    const [x1, y1] = (poly[i] as readonly [number, number]).map((v) => v * 1000) as [number, number];
    const [x2, y2] = (poly[(i + 1) % poly.length] as readonly [number, number]).map((v) => v * 1000) as [number, number];
    const cross = (x2 - x1) * (p.y - y1) - (y2 - y1) * (p.x - x1);
    if (cross === 0 && p.x >= Math.min(x1, x2) && p.x <= Math.max(x1, x2) && p.y >= Math.min(y1, y2) && p.y <= Math.max(y1, y2)) return true;
    if (y1 > p.y !== y2 > p.y && p.x < ((x2 - x1) * (p.y - y1)) / (y2 - y1) + x1) c = !c;
  }
  return c;
}

describe("w01 西崖内折点（服务端 bcb5bc65 的客户端对应）", () => {
  const map = polyMap(CLIFF, 220_000);
  const walk = (leg0: Leg, n: number, what: string): Leg | null => {
    let leg: Leg | null = leg0;
    for (let i = 0; i < n && leg !== null; i += 1) {
      const step = advanceLeg(map, leg, ADV_UM);
      if (insideOrOnUM(CLIFF, step.posUM)) throw new Error(`${what}：第 ${i} 帧落在崖内 ${JSON.stringify(step.posUM)}`);
      leg = step.leg;
    }
    return leg;
  };

  it("沿东面往西南滑，任一时刻转正西、西南西、正南等方向，没有一帧落在崖内", () => {
    for (let k = 0; k < 60; k += 1) {
      for (const turn of [180_000, 200_000, 160_000, 225_000, 270_000]) {
        const slid = walk(startLeg({ x: 19_800, y: 82_000 }, 225_000), k, `滑 ${k} 帧`);
        if (slid === null) continue;
        const at = legPosUM(slid, slid.dist);
        walk(startLeg({ x: Math.floor(at.x / 1000), y: Math.floor(at.y / 1000) }, turn), 40, `滑 ${k} 帧后转 ${turn}`);
      }
    }
  });
});
