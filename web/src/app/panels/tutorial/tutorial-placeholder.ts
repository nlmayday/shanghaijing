// 强制教学的占位步骤（合同前用；总指挥裁决：每步可见的 HUD 元素由服务端随步骤下发，客户端不写死在组件里）。
// 读 tutorial-placeholder.json 并校验：元素 ID 写错直接报错，不静默放行。合同落地后由服务端的步骤视图替代，这份文件删除。
import { HUD_ELEMENTS, type HudElement } from "../hud/hud-elements";
import placeholder from "./tutorial-placeholder.json";
import type { TutorialHighlight, TutorialStep } from "./tutorial-model";

interface RawHighlight {
  readonly kind: string;
  readonly element?: string;
  readonly markerId?: string;
  readonly pos?: { readonly x: number; readonly y: number };
}

interface RawStep {
  readonly index: number;
  readonly hintKey: string;
  readonly hudElements: readonly string[];
  readonly highlights: readonly RawHighlight[];
}

export interface PlaceholderConfig {
  readonly flowId?: string;
  readonly titleKey?: string;
  readonly steps: readonly RawStep[];
}

function element(id: string | undefined, where: string): HudElement {
  const hit = HUD_ELEMENTS.find((e) => e === id);
  if (hit === undefined) throw new Error(`tutorial-placeholder ${where}: unknown HUD element "${id ?? ""}"`);
  return hit;
}

function highlight(raw: RawHighlight, where: string): TutorialHighlight {
  if (raw.kind === "move") return { kind: "move" };
  if (raw.kind === "hud") return { kind: "hud", element: element(raw.element, where) };
  if (raw.kind === "world" && raw.markerId !== undefined && raw.pos !== undefined) return { kind: "world", markerId: raw.markerId, pos: raw.pos };
  throw new Error(`tutorial-placeholder ${where}: bad highlight "${raw.kind}"`);
}

export function placeholderForcedSteps(config: PlaceholderConfig = placeholder): readonly TutorialStep[] {
  const flowId = config.flowId ?? placeholder.flowId;
  const titleKey = config.titleKey ?? placeholder.titleKey;
  return config.steps.map((raw) => {
    const where = `step ${raw.index}`;
    return {
      flowId,
      stepId: `${flowId}.${raw.index}`,
      mode: "forced",
      index: raw.index,
      total: config.steps.length,
      titleKey,
      hintKey: raw.hintKey,
      hudElements: raw.hudElements.map((id) => element(id, where)),
      highlights: raw.highlights.map((h) => highlight(h, where)),
    };
  });
}
