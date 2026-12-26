// 总指挥 2026-12-26 E01 裁定③：被硬控时头顶出原创的灵光环（绕头转），人物略暗、轻微摇晃；HUD 那条保留。
// 控制很短时，头顶标记至少显示 minShowMs（0.6 秒），控制更长就显示全程。只影响画面。
import { describe, expect, it } from "vitest";
import config from "./fx-config.json";
import { createStunMarks, stunSway } from "./stun-mark";

describe("眩晕标记", () => {
  it("控制开始即出现；控制比 minShowMs 短时也至少显示 minShowMs", () => {
    const m = createStunMarks();
    expect(m.update(7n, false, 1000)).toBeNull();
    expect(m.update(7n, true, 1000)?.ageMs).toBe(0);
    expect(m.update(7n, false, 1200)).not.toBeNull();
    expect(m.update(7n, false, 1000 + config.stun.minShowMs)).toBeNull();
    expect(config.stun.minShowMs).toBe(600);
  });

  it("控制比 minShowMs 长时显示全程，解除后才消失", () => {
    const m = createStunMarks();
    m.update(7n, true, 0);
    expect(m.update(7n, true, 2000)?.ageMs).toBe(2000);
    expect(m.update(7n, false, 2001)).toBeNull();
  });

  it("显示期间按配置略暗、左右轻晃", () => {
    expect(config.stun.dim).toBeGreaterThan(0);
    expect(config.stun.dim).toBeLessThan(0.5);
    const sway = [0, 50, 100, 150, 200].map((t) => stunSway(t));
    expect(Math.max(...sway.map(Math.abs))).toBeLessThanOrEqual(config.stun.swayPx);
    expect(new Set(sway.map((v) => Math.sign(Math.round(v * 100)))).size).toBeGreaterThan(1);
  });

  it("只记显示中的，retain 清掉离开视野的", () => {
    const m = createStunMarks();
    m.update(7n, true, 0);
    m.retain(new Set());
    expect(m.update(7n, false, 100)).toBeNull();
  });
});
