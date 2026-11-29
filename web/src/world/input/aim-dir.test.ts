import { describe, expect, it } from "vitest";
import { worldDirOf } from "./aim-dir";

describe("拖拽向量换成世界方向", () => {
  it("屏幕向上：对应世界的东北方向，方向是单位向量", () => {
    const d = worldDirOf(0, -100)!;
    // 屏幕向上 = x + y 增大 = 世界的东北方向。
    expect(Math.hypot(d.x, d.y)).toBeCloseTo(1, 9);
    expect(d.x).toBeCloseTo(d.y, 9);
    expect(d.x).toBeGreaterThan(0);
  });

  it("屏幕向右：x − y 增大，即世界的东南方向", () => {
    const d = worldDirOf(100, 0)!;
    expect(d.x).toBeGreaterThan(0);
    expect(d.y).toBeLessThan(0);
    expect(d.x).toBeCloseTo(-d.y, 9);
  });

  it("向量长度不影响方向", () => {
    const a = worldDirOf(30, -10)!;
    const b = worldDirOf(300, -100)!;
    expect(a.x).toBeCloseTo(b.x, 9);
    expect(a.y).toBeCloseTo(b.y, 9);
  });

  it("零向量没有方向", () => {
    expect(worldDirOf(0, 0)).toBeNull();
  });
});
