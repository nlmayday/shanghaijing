import type { ReactNode } from "react";
import { questText, tq } from "../../i18n/quest";
import { DialogueBox, type DialogueLine, type DialogueOption } from "../../ui";
import { QuestTracker } from "../panels/hud/QuestTracker";
import type { HudQuestTracker } from "../panels/hud/quest-tracker-types";
import { QuestWindow, type QuestWindowProps } from "../panels/quest/QuestWindow";
import type { QuestEntry, QuestLogView } from "../panels/quest/quest-model";
import type { SampleState } from "./gallery-samples";

// P2-C08 样张：任务日志与详情（UI-QUEST-001、UI-QUEST-002）、HUD 任务追踪、对话框，各五种状态。
// 数据是写死的示例，不连服务端；文案键用任务表里的原创占位示例（loc.ui.quest.sample.*），不是正式剧情。

const noop = (): void => undefined;

const MAIN: QuestEntry = {
  questId: "sample-main",
  type: "main",
  titleKey: "loc.ui.quest.sample.main.title",
  summaryKey: "loc.ui.quest.sample.main.summary",
  state: "in_progress",
  objectives: [
    { objectiveId: "o1", textKey: "loc.ui.quest.sample.main.o1", current: 1, required: 1 },
    { objectiveId: "o2", textKey: "loc.ui.quest.sample.main.o2", current: 3, required: 8 },
    // P2-B21 目标前置：第三条要等第二条完成，灰显带锁。
    { objectiveId: "o3", textKey: "loc.ui.quest.sample.main.o3", current: 0, required: 1, lockedByKey: "loc.ui.quest.sample.main.o2" },
  ],
  rewards: [
    { rewardId: "r1", nameKey: "loc.ui.quest.sample.reward.exp", amount: 120, bound: true },
    { rewardId: "r2", nameKey: "loc.ui.quest.sample.reward.lingshi", amount: 30, bound: false },
    { rewardId: "r3", nameKey: "loc.ui.quest.sample.reward.pill", amount: 3, bound: true },
  ],
  altPathKey: "loc.ui.quest.sample.main.alt",
  tracked: true,
  redDot: false,
};

const SIDE_DONE: QuestEntry = {
  questId: "sample-side-1",
  type: "side",
  titleKey: "loc.ui.quest.sample.side1.title",
  summaryKey: "loc.ui.quest.sample.side1.summary",
  state: "submittable",
  objectives: [{ objectiveId: "o1", textKey: "loc.ui.quest.sample.side1.o1", current: 1, required: 1 }],
  rewards: [{ rewardId: "r1", nameKey: "loc.ui.quest.sample.reward.pill", amount: 2, bound: true }],
  altPathKey: null,
  tracked: true,
  redDot: true,
};

const SIDE_OPEN: QuestEntry = {
  questId: "sample-side-2",
  type: "side",
  titleKey: "loc.ui.quest.sample.side2.title",
  summaryKey: "loc.ui.quest.sample.side2.summary",
  state: "in_progress",
  objectives: [{ objectiveId: "o1", textKey: "loc.ui.quest.sample.side2.o1", current: 0, required: 1 }],
  rewards: [{ rewardId: "r1", nameKey: "loc.ui.quest.sample.reward.lingshi", amount: 15, bound: false }],
  altPathKey: null,
  tracked: true,
  redDot: false,
};

/** 追踪上限按 02_requirements/14 §3 的 8 条示例（待裁决）；HUD 显示条数另读 hud-config.json。 */
export const SAMPLE_QUEST_LOG: QuestLogView = { entries: [MAIN, SIDE_DONE, SIDE_OPEN], trackLimit: 8 };

export const questSampleProps = (): QuestWindowProps => ({
  phase: "ready",
  log: SAMPLE_QUEST_LOG,
  submit: { state: "idle" },
  bagFull: false,
  initialQuestId: MAIN.questId,
  initial: { x: 0, y: 0 },
  onClose: noop,
  onTrack: noop,
  onUntrack: noop,
  onSubmit: noop,
  onAbandon: noop,
});

export function questSample(state: SampleState): ReactNode {
  const base = { ...questSampleProps(), inline: true };
  switch (state) {
    case "loading":
      return <QuestWindow {...base} phase="loading" />;
    case "empty":
      return <QuestWindow {...base} log={{ entries: [], trackLimit: 8 }} />;
    case "error":
      return <QuestWindow {...base} phase="error" errorText={tq("loc.ui.quest.sample.error")} onRetry={noop} />;
    case "disabled":
      return <QuestWindow {...base} phase="disabled" disabledReason={tq("loc.ui.quest.sample.frozen")} />;
    default:
      return <QuestWindow {...base} initialQuestId={SIDE_DONE.questId} bagFull />;
  }
}

/** HUD 追踪示例：主线寻路中，一条可提交，一条进行中。 */
export const SAMPLE_TRACKER: HudQuestTracker = {
  phase: "ready",
  entries: [
    { questId: MAIN.questId, titleKey: MAIN.titleKey, objectiveKey: "loc.ui.quest.sample.main.o2", current: 3, required: 8, submittable: false },
    { questId: SIDE_DONE.questId, titleKey: SIDE_DONE.titleKey, objectiveKey: "loc.ui.quest.sample.side1.o1", current: 1, required: 1, submittable: true },
    { questId: SIDE_OPEN.questId, titleKey: SIDE_OPEN.titleKey, objectiveKey: "loc.ui.quest.sample.side2.o1", current: 0, required: 1, submittable: false },
    // 第 4、5 条只在追踪栏里（展示“另有 N 条”的收起与展开）。
    { questId: "sample-side-3", titleKey: "loc.ui.quest.sample.side3.title", objectiveKey: "loc.ui.quest.sample.side3.o1", current: 0, required: 1, submittable: false, lockedByKey: "loc.ui.quest.sample.side3.pre" },
    { questId: "sample-side-4", titleKey: "loc.ui.quest.sample.side4.title", objectiveKey: "loc.ui.quest.sample.side4.o1", current: 2, required: 6, submittable: false },
  ],
  navigatingId: MAIN.questId,
  navigationFailed: false,
};

/** 给 HUD 用的追踪属性（样张与整屏预览）：文案取任务表里的示例键。 */
export const SAMPLE_TRACKER_PROPS = { tracker: SAMPLE_TRACKER, resolve: questText, onNavigate: noop } as const;

function trackerFor(state: SampleState): HudQuestTracker {
  switch (state) {
    case "loading":
      return { ...SAMPLE_TRACKER, phase: "loading" };
    case "empty":
      return { ...SAMPLE_TRACKER, entries: [] };
    case "error":
      return { ...SAMPLE_TRACKER, phase: "error" };
    case "disabled":
      return { ...SAMPLE_TRACKER, phase: "disabled", disabledReason: tq("loc.ui.quest.sample.dead"), navigatingId: null };
    default:
      return { ...SAMPLE_TRACKER, navigationFailed: true };
  }
}

// 正常态示例里主线寻路连续失败（已停止并提示）；整屏预览里是寻路中。
export function questTrackerSample(state: SampleState): ReactNode {
  return (
    <div className="gallery-tracker">
      <QuestTracker tracker={trackerFor(state)} resolve={questText} onNavigate={noop} />
    </div>
  );
}

const LINES: readonly DialogueLine[] = [
  { lineKey: "loc.ui.quest.sample.line1", speakerKey: "loc.ui.quest.sample.npc" },
  { lineKey: "loc.ui.quest.sample.line2", speakerKey: "loc.ui.quest.sample.npc" },
];

const OPTIONS: readonly DialogueOption[] = [
  { optionId: "help", textKey: "loc.ui.quest.sample.opt_help", affectsResult: true },
  { optionId: "ask", textKey: "loc.ui.quest.sample.opt_ask", affectsResult: false },
];

// 对话框：正常态只有一屏加两个选项（一个影响任务结果、一个不影响），直接看到选项；多屏翻页见组件测试。
export function dialogueSample(state: SampleState): ReactNode {
  const common = { lines: LINES, options: OPTIONS, skippable: true, inline: true, resolve: questText, onLinePresented: noop, onSkip: noop, onChoose: noop, onFinish: noop } as const;
  switch (state) {
    case "loading":
      return <DialogueBox {...common} view="loading" />;
    case "empty":
      return <DialogueBox {...common} view="empty" emptyText={tq("loc.ui.quest.sample.empty")} />;
    case "error":
      return <DialogueBox {...common} view="error" errorText={tq("loc.ui.quest.sample.error")} />;
    case "disabled":
      return <DialogueBox {...common} view="disabled" disabledReason={tq("loc.ui.quest.sample.disabled")} />;
    default:
      return <DialogueBox {...common} view="ready" lines={LINES.slice(1)} />;
  }
}
