// 任务面板测试用的示例视图：文案键故意用不在文案表里的键，界面按“缺键显示键名”显示，测试直接对键名断言。
import type { QuestEntry, QuestLogView } from "./quest-model";

export function quest(questId: string, over: Partial<QuestEntry> = {}): QuestEntry {
  return {
    questId,
    type: "main",
    titleKey: `test.quest.${questId}.title`,
    summaryKey: `test.quest.${questId}.summary`,
    state: "in_progress",
    objectives: [{ objectiveId: `${questId}-o1`, textKey: `test.quest.${questId}.o1`, current: 2, required: 5 }],
    rewards: [
      { rewardId: `${questId}-r1`, nameKey: `test.item.${questId}.r1`, amount: 3, bound: true },
      { rewardId: `${questId}-r2`, nameKey: `test.item.${questId}.r2`, amount: 1, bound: false },
    ],
    altPathKey: null,
    tracked: false,
    redDot: false,
    ...over,
  };
}

export const LOG: QuestLogView = {
  entries: [
    quest("m1", { type: "main", tracked: true, altPathKey: "test.quest.m1.alt" }),
    quest("s1", { type: "side", state: "submittable", redDot: true, objectives: [{ objectiveId: "s1-o1", textKey: "test.quest.s1.o1", current: 5, required: 5 }] }),
    quest("s2", { type: "side" }),
    quest("b1", { type: "bounty" }),
  ],
  trackLimit: 8,
};
