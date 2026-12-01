// 新手引导的展示数据（P2-C09；02_requirements/14 §7.2、§7.3；04_ux/01 §8）。
// 步骤、可见元素、高亮对象、能否跳过都由服务端下发；客户端只按“当前步骤”显示，不自己记步骤、不判定完成。
// 合同合入前用样张数据，字段名以合同为准再对齐。
import type { HudElement } from "../hud/hud-elements";

export type TutorialMode = "forced" | "optional";

/** 高亮对象：HUD 元素、PC 的移动提示（对应手机的摇杆）、世界里的标记（目标光圈，由世界层投影到屏幕）。 */
export type TutorialHighlight =
  | { readonly kind: "hud"; readonly element: HudElement }
  | { readonly kind: "move" }
  | { readonly kind: "world"; readonly markerId: string };

export interface TutorialStep {
  /** 流程 ID：强制教学一条流程；精英预警、属性比较、分解与锁定各一条。 */
  readonly flowId: string;
  readonly stepId: string;
  readonly mode: TutorialMode;
  /** 第几步（从 1 起）与总步数，服务端给。 */
  readonly index: number;
  readonly total: number;
  /** 教学名与提示条文字，服务端下发的文案键。 */
  readonly titleKey: string;
  readonly hintKey: string;
  /** 强制教学这一步可见的 HUD 元素；可跳过教学不限制 HUD。 */
  readonly hudElements: readonly HudElement[];
  readonly highlights: readonly TutorialHighlight[];
}

/** 跳过后直接得到的东西（02_requirements/14 §7.2：同等绑定基础装备，不发额外资源）。 */
export interface TutorialGrant {
  readonly nameKey: string;
  readonly amount: number;
  readonly bound: boolean;
}

/** 服务端允许一键跳过强制教学时才有（账号已有角色完成过教学）。 */
export interface TutorialSkipOffer {
  readonly grants: readonly TutorialGrant[];
}

export type TutorialView =
  | { readonly phase: "loading" }
  | { readonly phase: "ready"; readonly step: TutorialStep | null; readonly skipOffer: TutorialSkipOffer | null }
  | { readonly phase: "error"; readonly errorText: string }
  | { readonly phase: "disabled"; readonly step: TutorialStep | null; readonly disabledReason: string };

export type FlowEdge = "enter" | "exit";

/** 当前显示的步骤：只有就绪与禁用两态带步骤。 */
export function currentStep(view: TutorialView): TutorialStep | null {
  return view.phase === "ready" || view.phase === "disabled" ? view.step : null;
}

/** 给 Hud 的可见元素白名单：强制教学中取这一步的名单；不在强制教学、加载中或读取失败时不限制（玩家照常能玩）。 */
export function hudWhitelist(view: TutorialView): readonly HudElement[] | undefined {
  const step = currentStep(view);
  return step !== null && step.mode === "forced" ? step.hudElements : undefined;
}

/** 可跳过教学的重看列表（设置页帮助一栏）。 */
export type HelpEntryState = "locked" | "available" | "done" | "skipped";

export interface TutorialHelpEntry {
  readonly flowId: string;
  readonly titleKey: string;
  readonly descKey: string;
  readonly state: HelpEntryState;
  /** 未解锁时的说明文案键（服务端给，例如“炼气后期解锁”）。 */
  readonly lockedReasonKey?: string;
}
