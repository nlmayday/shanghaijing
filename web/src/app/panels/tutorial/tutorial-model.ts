// 新手引导的展示数据（P2-C09；02_requirements/14 §7.2、§7.3；04_ux/01 §8）。
// 步骤、可见元素、高亮对象、能否跳过都由服务端下发；客户端只按“当前步骤”显示，不自己记步骤、不判定完成。
// 合同合入前用样张数据，字段名以合同为准再对齐。
import { useRef } from "react";
import type { HudElement } from "../hud/hud-elements";

export type TutorialMode = "forced" | "optional";

/** 世界坐标（米，x 向东、y 向北，与地图同一口径）。 */
export interface WorldPos {
  readonly x: number;
  readonly y: number;
}

/**
 * 高亮对象：HUD 元素、PC 的移动提示（对应手机的摇杆）、世界里的标记（目标光圈）。
 * 世界标记给世界坐标（米），由客户端按当前镜头投影到屏幕、跟着镜头走（总指挥对 P2-C09 的裁决 8）；只有锚在 HUD 上的提示用相对屏幕的位置。
 */
export type TutorialHighlight =
  | { readonly kind: "hud"; readonly element: HudElement }
  | { readonly kind: "move" }
  | { readonly kind: "world"; readonly markerId: string; readonly pos: WorldPos };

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

type Whitelist = readonly HudElement[] | undefined;

/**
 * 给 Hud 的可见元素白名单（undefined＝不限制）：
 * - 强制教学中取这一步的名单（服务端随步骤下发）；可跳过教学、没有教学时不限制；
 * - 加载中、重连中（禁用且没有步骤）保持上一步的名单，不闪出完整 HUD；
 * - 读取失败显示完整 HUD，另有错误提示，不把玩家卡住。
 */
export function hudWhitelist(view: TutorialView, previous?: Whitelist): Whitelist {
  if (view.phase === "error") return undefined;
  if (view.phase === "loading") return previous;
  const step = currentStep(view);
  if (step === null) return view.phase === "disabled" ? previous : undefined;
  return step.mode === "forced" ? step.hudElements : undefined;
}

/** 记住上一次的名单，按 hudWhitelist 的规则给 Hud。 */
export function useHudWhitelist(view: TutorialView): Whitelist {
  const last = useRef<Whitelist>(undefined);
  const next = hudWhitelist(view, last.current);
  last.current = next;
  return next;
}

/** 可跳过教学的重看列表（设置页帮助一栏）。 */
export type HelpEntryState = "locked" | "available" | "in_progress" | "done" | "skipped";

export interface TutorialHelpEntry {
  readonly flowId: string;
  readonly titleKey: string;
  /** 说明文案键；服务端的帮助列表不带说明（P2-B15），没有时不显示这一行。 */
  readonly descKey?: string;
  readonly state: HelpEntryState;
  /** 现在能否重看（服务端判定）；没给按“已完成或已跳过才能重看”。 */
  readonly canReplay?: boolean;
  /** 未解锁时的说明文案键（服务端给，例如“炼气后期解锁”）。 */
  readonly lockedReasonKey?: string;
}
