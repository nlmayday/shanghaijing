import { describe, expect, it } from "vitest";
import { facingTowardMdeg } from "./content/qingming/facing";
import { arcSweep, effectPhase, orbitAngle, shockRings } from "./effect-pose";

describe("程序化技能特效的姿态（纯函数）", () => {
  it("延迟内未开始，持续期内进度 0 到 1，之后结束", () => {
    expect(effectPhase(50, 100, 200)).toEqual({ phase: "pending" });
    expect(effectPhase(100, 100, 200)).toEqual({ phase: "live", t: 0 });
    expect(effectPhase(200, 100, 200)).toEqual({ phase: "live", t: 0.5 });
    expect(effectPhase(300, 100, 200)).toEqual({ phase: "done" });
    expect(effectPhase(0, 0, 0)).toEqual({ phase: "done" });
  });

  it("剑光弧：刀头先扫过、刀尾跟上，最后渐隐", () => {
    const a = arcSweep(0.2);
    const b = arcSweep(0.6);
    expect(a.head).toBeGreaterThan(a.tail);
    expect(b.head).toBeGreaterThanOrEqual(a.head);
    expect(b.tail).toBeGreaterThan(a.tail);
    expect(arcSweep(1).alpha).toBeLessThan(arcSweep(0.3).alpha);
    expect(arcSweep(1).head).toBe(1);
  });

  it("剑阵剑影绕圈：各把剑均匀分布并随时间转动", () => {
    const a0 = orbitAngle(0, 4, 0, 1000);
    const a1 = orbitAngle(1, 4, 0, 1000);
    expect(a1 - a0).toBeCloseTo(Math.PI / 2, 9);
    expect(orbitAngle(0, 4, 250, 1000) - a0).toBeCloseTo(Math.PI / 2, 9);
  });

  it("落地冲击：几道环由内向外扩散，越外越淡", () => {
    const rings = shockRings(0.5, 3);
    expect(rings).toHaveLength(3);
    for (const r of rings) {
      expect(r.scale).toBeGreaterThanOrEqual(0);
      expect(r.scale).toBeLessThanOrEqual(1);
    }
    expect(rings[0]?.scale ?? 0).toBeGreaterThan(rings[2]?.scale ?? 0);
  });

  it("朝向：从起点指向目标，东为 0，逆时针为正（千分度）", () => {
    expect(facingTowardMdeg({ xMm: 0, yMm: 0 }, { xMm: 1000, yMm: 0 })).toBe(0);
    expect(facingTowardMdeg({ xMm: 0, yMm: 0 }, { xMm: 0, yMm: 1000 })).toBe(90000);
    expect(facingTowardMdeg({ xMm: 0, yMm: 0 }, { xMm: 0, yMm: 0 })).toBeNull();
  });
});
