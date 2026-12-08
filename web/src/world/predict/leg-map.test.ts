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
