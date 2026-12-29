// 世界里的教学文案查找：服务端下发的物品名键（一键跳过的发放物）要查物品文案表（C16 第 20 步，2026-12-30 实跑确认框显示了原键）。
import { describe, expect, it } from "vitest";
import { tt } from "../i18n/tutorial";
import { worldTutorialText } from "./tutorial-text";

describe("worldTutorialText", () => {
  it("物品名键查物品文案表", () => {
    expect(worldTutorialText("loc.item.eq_lq_wpn_qm.name")).toBe("月痕青锋");
  });
  it("教学文案键照旧查教学表", () => {
    expect(worldTutorialText("loc.ui.tutorial.skip_forced")).toBe(tt("loc.ui.tutorial.skip_forced"));
  });
});
