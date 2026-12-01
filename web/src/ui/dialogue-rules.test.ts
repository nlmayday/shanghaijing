import { describe, expect, it } from "vitest";
import { checkDialogueScript, countHan, DIALOGUE_LIMITS } from "./dialogue-rules";

describe("对白内容规则（03_content/09 §1、02_requirements/14 §13）", () => {
  it("上限读配置：单屏 70 个汉字，连续 4 屏", () => {
    expect(DIALOGUE_LIMITS).toEqual({ maxHanPerScreen: 70, maxScreens: 4 });
  });

  it("只数汉字，标点、数字、变量占位不计", () => {
    expect(countHan("山海，1{player_name}。玄劫")).toBe(4);
  });

  it("合规的对白没有问题", () => {
    expect(checkDialogueScript(["山".repeat(70), "海", "玄", "劫"])).toEqual([]);
  });

  it("单屏超 70 字报出哪一屏、多少字", () => {
    expect(checkDialogueScript(["短", "山".repeat(71)])).toEqual([{ kind: "screen-too-long", index: 1, count: 71, limit: 70 }]);
  });

  it("连续超过 4 屏报出屏数", () => {
    expect(checkDialogueScript(["一", "二", "三", "四", "五"])).toEqual([{ kind: "too-many-screens", index: -1, count: 5, limit: 4 }]);
  });
});
