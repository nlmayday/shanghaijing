import type { ReactNode } from "react";
import { rid } from "../../assets/manifest";
import { tr } from "../../i18n/realm-panel";
import { RealmWindow, type RealmWindowProps } from "../panels/realm/RealmWindow";
import type { ArtsView, RealmView } from "../panels/realm/realm-model";
import type { SampleState } from "./gallery-samples";
import { SAMPLE_ROLE_NODE } from "./gallery-hud-samples";

// P2 界面骨架样张：境界与修为（UI-REALM-001）与功法与技能（UI-ART-001）五种状态。数据是写死的示例，不连服务端；
// 数值只为排版示意，实际全部由服务端视图给出。图标用已登记的技能与功法图标资源 ID。

const noop = (): void => undefined;
export const SAMPLE_NOW_MS = Date.UTC(2026, 11, 2, 12, 0);

// 同一屏的示例数据来自同一个示例角色：境界节点与 HUD 自身状态、角色窗口一致（总指挥 2026-12-02）。
export const SAMPLE_REALM: RealmView = {
  node: SAMPLE_ROLE_NODE,
  cultivation: { current: 620, needed: 1000 },
  full: false,
  nextNode: SAMPLE_ROLE_NODE + 1,
  nextUnlocks: [tr("loc.ui.realm.sample.unlock_skill"), tr("loc.ui.realm.sample.unlock_soul"), tr("loc.ui.realm.sample.unlock_shop")],
  nextFreeExpand: { node: 5, bagSlots: 10, warehouseSlots: 20 },
  breakthroughEntry: null,
};

export const FULL_REALM: RealmView = {
  ...SAMPLE_REALM,
  node: 4,
  cultivation: { current: 3500, needed: 3500 },
  full: true,
  nextNode: 5,
  breakthroughEntry: { temporary: true },
};

const TOP_REALM: RealmView = { ...SAMPLE_REALM, node: 20, cultivation: { current: 0, needed: 0 }, nextNode: null, nextUnlocks: [], nextFreeExpand: null };

export const SAMPLE_ARTS: ArtsView = {
  manualUnlockNode: 3,
  manuals: [
    { id: "qmj_sha", nameKey: "loc.manual.qmj_sha.name", iconId: rid("SKL_QMJSHA_DEFAULT_ICON_V001"), active: true, nodes: [{ node: 3, text: tr("loc.ui.realm.sample.sha_1"), unlocked: true }, { node: 5, text: tr("loc.ui.realm.sample.sha_2"), unlocked: false }] },
    { id: "qmj_qing", nameKey: "loc.manual.qmj_qing.name", iconId: rid("SKL_QMJQING_DEFAULT_ICON_V001"), active: false, nodes: [{ node: 3, text: tr("loc.ui.realm.sample.qing_1"), unlocked: true }, { node: 5, text: tr("loc.ui.realm.sample.qing_2"), unlocked: false }] },
  ],
  switchCost: { free: true, amount: null },
  switchReadyAtMs: null,
  slots: [
    { skillId: "qmj_a1", unlockNode: null },
    { skillId: "qmj_a2", unlockNode: null },
    { skillId: null, unlockNode: null },
  ],
  skills: [
    { id: "qmj_a1", nameKey: "loc.skill.qmj_a1.name", iconId: rid("SKL_QMJA1_DEFAULT_ICON_V001"), unlockNode: null, readyAtMs: SAMPLE_NOW_MS + 3_000 },
    { id: "qmj_a2", nameKey: "loc.skill.qmj_a2.name", iconId: rid("SKL_QMJA2_DEFAULT_ICON_V001"), unlockNode: null, readyAtMs: null },
    { id: "qmj_a3", nameKey: "loc.skill.qmj_a3.name", iconId: rid("SKL_QMJA3_DEFAULT_ICON_V001"), unlockNode: null, readyAtMs: null },
    { id: "qmj_s1", nameKey: "loc.skill.qmj_s1.name", iconId: rid("SKL_QMJS1_DEFAULT_ICON_V001"), manualId: "qmj_sha", unlockNode: null, readyAtMs: null },
    { id: "qmj_s2", nameKey: "loc.skill.qmj_s2.name", iconId: rid("SKL_QMJS2_DEFAULT_ICON_V001"), manualId: "qmj_sha", unlockNode: 5, readyAtMs: null },
    { id: "qmj_q1", nameKey: "loc.skill.qmj_q1.name", iconId: rid("SKL_QMJQ1_DEFAULT_ICON_V001"), manualId: "qmj_qing", unlockNode: null, readyAtMs: null },
  ],
  ruleViolation: null,
};

const commonProps = (initialTab: RealmWindowProps["initialTab"]): RealmWindowProps => ({
  phase: "ready",
  initialTab,
  realm: SAMPLE_REALM,
  arts: SAMPLE_ARTS,
  nodeUp: null,
  nowMs: SAMPLE_NOW_MS,
  inCombat: false,
  outsideSafeZone: false,
  inline: true,
  initial: { x: 0, y: 0 },
  onClose: noop,
  onBreakthrough: noop,
  onDismissNodeUp: noop,
  onConfirmSwitch: noop,
  onDecision: noop,
  onDraftLoadout: noop,
  onSubmitLoadout: noop,
});

function sharedState(common: RealmWindowProps, state: SampleState): ReactNode | null {
  if (state === "loading") return <RealmWindow {...common} phase="loading" realm={null} arts={null} />;
  if (state === "error") return <RealmWindow {...common} phase="error" errorText={tr("loc.ui.realm.sample.error")} onRetry={noop} />;
  if (state === "disabled") return <RealmWindow {...common} phase="disabled" disabledReason={tr("loc.ui.realm.sample.disabled")} />;
  return null;
}

/** 境界页：空态示范最高境界（没有下一节点）；正常态示范修为圆满、临时突破入口与节点提升提示。 */
export function realmSample(state: SampleState): ReactNode {
  const common = commonProps("realm");
  const shared = sharedState(common, state);
  if (shared !== null) return shared;
  if (state === "empty") return <RealmWindow {...common} realm={TOP_REALM} />;
  const nodeUp = { node: 4, attrs: [{ label: tr("loc.ui.realm.sample.attr_hp"), before: 520, after: 610 }, { label: tr("loc.ui.realm.sample.attr_attack"), before: 48, after: 56 }], unlocks: [tr("loc.ui.realm.sample.unlock_skill")] };
  return <RealmWindow {...common} realm={FULL_REALM} nodeUp={nodeUp} />;
}

/** 功法页：空态示范功法尚未开启；正常态示范切换冷却、装配规则不成立与技能冷却。 */
export function artsSample(state: SampleState): ReactNode {
  const common = commonProps("arts");
  const shared = sharedState(common, state);
  if (shared !== null) return shared;
  if (state === "empty") return <RealmWindow {...common} arts={{ ...SAMPLE_ARTS, manuals: [] }} />;
  const arts: ArtsView = { ...SAMPLE_ARTS, switchCost: { free: false, amount: 1200 }, switchReadyAtMs: SAMPLE_NOW_MS + 754_000, ruleViolation: tr("loc.ui.realm.sample.violation") };
  return <RealmWindow {...common} arts={arts} />;
}
