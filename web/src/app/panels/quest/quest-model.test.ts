import { describe, expect, it } from "vitest";
import { canAbandon, entriesOf, QUEST_TABS, QUEST_TYPES, showsRedDot } from "./quest-model";
import { quest } from "./test-helpers";

describe("任务日志视图模型", () => {
  it("类型含主线、支线、悬赏、试炼、周任务；本阶段只显示主线与支线两个页签", () => {
    expect([...QUEST_TYPES]).toEqual(["main", "side", "bounty", "trial", "weekly"]);
    expect([...QUEST_TABS]).toEqual(["main", "side"]);
  });

  it("按类型分组，保持服务端给的顺序", () => {
    const entries = [quest("m1", { type: "main" }), quest("s1", { type: "side" }), quest("s2", { type: "side" }), quest("b1", { type: "bounty" })];
    expect(entriesOf(entries, "side").map((q) => q.questId)).toEqual(["s1", "s2"]);
    expect(entriesOf(entries, "main").map((q) => q.questId)).toEqual(["m1"]);
  });

  it("红点只在服务端标了红点且任务可提交时显示；看过后（本地已看集合）不再显示", () => {
    expect(showsRedDot(quest("a", { state: "submittable", redDot: true }), new Set())).toBe(true);
    expect(showsRedDot(quest("a", { state: "in_progress", redDot: true }), new Set())).toBe(false);
    expect(showsRedDot(quest("a", { state: "submittable", redDot: false }), new Set())).toBe(false);
    expect(showsRedDot(quest("a", { state: "submittable", redDot: true }), new Set(["a#submittable"]))).toBe(false);
  });

  it("已看按任务 ID + 状态记：状态变化后红点重新出现", () => {
    expect(showsRedDot(quest("a", { state: "submittable", redDot: true }), new Set(["a#in_progress"]))).toBe(true);
  });

  it("只有支线能放弃；主线不能；奖励结算中的支线也不能", () => {
    expect(canAbandon(quest("m", { type: "main" }))).toBe(false);
    expect(canAbandon(quest("s", { type: "side", state: "in_progress" }))).toBe(true);
    expect(canAbandon(quest("s", { type: "side", state: "settling" }))).toBe(false);
  });
});
