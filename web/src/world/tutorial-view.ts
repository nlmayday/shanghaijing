// 教学接线（P2-B15；02_requirements/14 §7；DEC-2026-157）：服务端下发的当前一步（TutorialStepUpdate）
// 换成引导面板的展示数据。步骤、可见元素、高亮、跳过资格都以服务端为准，客户端不自己记步骤、不判定完成。
import type { TutorialHighlight as PbHighlight, TutorialStep as PbStep, TutorialStepUpdate } from "../gen/shj/v1/world_progress_pb";
import { TutorialMode } from "../gen/shj/v1/world_progress_pb";
import { HUD_ELEMENTS, type HudElement } from "../app/panels/hud/hud-elements";
import type { TutorialHighlight, TutorialSkipOffer, TutorialStep, TutorialView } from "../app/panels/tutorial/tutorial-model";

const MM_PER_M = 1000;

const asHudElement = (id: string): HudElement | null => HUD_ELEMENTS.find((e) => e === id) ?? null;

function highlightOf(h: PbHighlight): TutorialHighlight | null {
  const t = h.target;
  switch (t.case) {
    case "hud": {
      const element = asHudElement(t.value.element);
      return element === null ? null : { kind: "hud", element };
    }
    case "move":
      return { kind: "move" };
    case "world": {
      const p = t.value.position;
      return { kind: "world", markerId: t.value.markerId, pos: { x: (p?.xMm ?? 0) / MM_PER_M, y: (p?.yMm ?? 0) / MM_PER_M } };
    }
    default:
      return null;
  }
}

function stepOf(s: PbStep): TutorialStep {
  return {
    flowId: s.flowId,
    stepId: s.stepId,
    mode: s.mode === TutorialMode.OPTIONAL ? "optional" : "forced",
    index: s.index,
    total: s.total,
    titleKey: s.titleKey,
    hintKey: s.hintKey,
    hudElements: s.hudElements.map(asHudElement).filter((e): e is HudElement => e !== null),
    highlights: s.highlights.map(highlightOf).filter((h): h is TutorialHighlight => h !== null),
  };
}

function skipOfferOf(u: TutorialStepUpdate): TutorialSkipOffer | null {
  if (u.skipOffer === undefined) return null;
  return { grants: u.skipOffer.grants.map((g) => ({ nameKey: g.nameKey, amount: Number(g.amount), bound: g.bound })) };
}

/** 当前教学 → 面板数据；没有教学为就绪、无步骤（面板不显示，HUD 不限制）。 */
export function tutorialViewOf(update: TutorialStepUpdate | null): TutorialView {
  if (update?.step === undefined || update === null) return { phase: "ready", step: null, skipOffer: null };
  return { phase: "ready", step: stepOf(update.step), skipOffer: skipOfferOf(update) };
}

/** 地上有自己的专属掉落（ISS-331 教学武器掉在脚边）时，当前一步的高亮改为指向它；捡起后服务端的高亮（背包）恢复。 */
export function withPersonalDrop(view: TutorialView, drop: { readonly dropId: string; readonly x: number; readonly y: number } | null): TutorialView {
  if (drop === null || view.phase !== "ready" || view.step === null) return view;
  const highlight: TutorialHighlight = { kind: "world", markerId: `drop:${drop.dropId}`, pos: { x: drop.x, y: drop.y } };
  return { ...view, step: { ...view.step, highlights: [highlight] } };
}
