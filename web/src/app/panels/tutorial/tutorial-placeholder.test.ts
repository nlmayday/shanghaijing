import { describe, expect, it } from "vitest";
import { HUD_ELEMENTS } from "../hud/hud-elements";
import { placeholderForcedSteps } from "./tutorial-placeholder";

// 总指挥裁决：每步可见的 HUD 元素由服务端随步骤下发；合同前放一份占位配置，不写死在组件里。
describe("强制教学占位配置", () => {
  it("五步，序号连续，可见元素都是 HUD 元素 ID", () => {
    const steps = placeholderForcedSteps();
    expect(steps.map((s) => s.index)).toEqual([1, 2, 3, 4, 5]);
    for (const s of steps) {
      expect(s.mode).toBe("forced");
      for (const e of s.hudElements) expect(HUD_ELEMENTS as readonly string[], `${s.stepId} ${e}`).toContain(e);
    }
  });

  it("第一步不放出任何 HUD 元素，只有移动提示与目标光圈（世界坐标）", () => {
    const first = placeholderForcedSteps()[0];
    expect(first?.hudElements).toEqual([]);
    expect(first?.highlights.map((h) => h.kind)).toEqual(["move", "world"]);
  });

  it("配置里的元素 ID 写错时报错，不静默放行", () => {
    expect(() => placeholderForcedSteps({ steps: [{ index: 1, hintKey: "k", hudElements: ["nope"], highlights: [] }] })).toThrow(/nope/u);
  });
});
