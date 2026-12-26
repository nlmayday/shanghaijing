// 手感裁定⑥：击杀那一帧画面“跳一下”的原因是头顶名字条错开在成员离开时瞬间重排（整块落下一个名字条高）。
// 改成显示值按时间常数缓动到目标值：不瞬跳，约 plateEaseMs 内基本到位；新出现的名字条直接落在目标位置。
import { describe, expect, it } from "vitest";
import config from "../render-config.json";
import { createPlateEase } from "./plate-ease";

describe("名字条错开缓动", () => {
  it("新出现的名字条直接取目标值", () => {
    const e = createPlateEase();
    expect(e.step(1n, -34, 1000)).toBe(-34);
  });

  it("目标变了不瞬跳：下一帧只走一小段，5 个 plateEaseMs 后到位", () => {
    const e = createPlateEase();
    e.step(1n, -34, 1000);
    const next = e.step(1n, 0, 1016);
    expect(next).toBeLessThan(-20);
    let v = next;
    for (let t = 1032; t <= 1000 + config.plateEaseMs * 5; t += 16) v = e.step(1n, 0, t);
    expect(Math.abs(v)).toBeLessThan(1);
  });

  it("离开视野的名字条清掉记录", () => {
    const e = createPlateEase();
    e.step(1n, -34, 1000);
    e.retain(new Set());
    expect(e.step(1n, 0, 1016)).toBe(0);
  });
});
