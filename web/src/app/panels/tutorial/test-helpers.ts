// 新手引导测试用的示例步骤：文案键故意用不在文案表里的键，界面按“缺键显示键名”显示，测试直接对键名断言。
import type { TutorialStep, TutorialView } from "./tutorial-model";

export function step(stepId: string, over: Partial<TutorialStep> = {}): TutorialStep {
  return {
    flowId: "test.forced",
    stepId,
    mode: "forced",
    index: 1,
    total: 5,
    titleKey: "test.tutorial.forced.title",
    hintKey: `test.tutorial.${stepId}.hint`,
    hudElements: [],
    highlights: [{ kind: "move" }, { kind: "world", markerId: "goal", pos: { x: 10, y: 20 } }],
    ...over,
  };
}

export const ready = (s: TutorialStep | null, skipOffer: Extract<TutorialView, { phase: "ready" }>["skipOffer"] = null): TutorialView => ({ phase: "ready", step: s, skipOffer });

export const OPTIONAL_FLOWS = ["test.elite_warning", "test.stat_compare", "test.lock_salvage"] as const;

export const optional = (flowId: string): TutorialStep =>
  step(`${flowId}.1`, { flowId, mode: "optional", index: 1, total: 1, titleKey: `${flowId}.title`, hudElements: [], highlights: [{ kind: "hud", element: "skills" }] });
