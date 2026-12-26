import { describe, expect, it } from "vitest";
import { hintCovered } from "./tutorial-yield";

// 总指挥 2026-12-26：功法面板盖住半截“精英预警”提示条。系统窗口与提示条有重叠就让开；不重叠（例如在右侧的背包）照常显示。
describe("提示条是否被系统窗口盖住", () => {
  const hint = { left: 680, top: 80, right: 1240, bottom: 132 };
  it("有窗口与提示条重叠：让开", () => {
    expect(hintCovered(hint, [{ left: 680, top: 100, right: 1240, bottom: 600 }])).toBe(true);
  });
  it("窗口都不重叠（只挨着边也不算）、没有窗口、量不到提示条：不让开", () => {
    expect(hintCovered(hint, [{ left: 1300, top: 100, right: 1700, bottom: 700 }, { left: 680, top: 132, right: 1240, bottom: 600 }])).toBe(false);
    expect(hintCovered(hint, [])).toBe(false);
    expect(hintCovered(null, [{ left: 0, top: 0, right: 1920, bottom: 1080 }])).toBe(false);
  });
});
