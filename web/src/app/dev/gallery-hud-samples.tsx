import type { ReactNode } from "react";
import { StatusCategory } from "../../gen/shj/v1/world_combat_pb";
import { t } from "../../i18n";
import { th } from "../../i18n/hud";
import { createBufferedTelemetry } from "../../telemetry/ui-events";
import { Icon, Tooltip } from "../../ui";
import Hud from "../panels/hud/Hud";
import { ControlAlert } from "../panels/hud/ControlAlert";
import { DangerPrompt } from "../panels/hud/DangerPrompt";
import { DeathPanel } from "../panels/hud/DeathPanel";
import { LostDialog, NetBadge, NetBanner } from "../panels/hud/NetStatus";
import { SkillBar } from "../panels/hud/SkillBar";
import { SkillTip } from "../panels/hud/SkillTip";
import { EMPTY_SKILL_BAR, NO_SKILL_TIP, type HudSkill, type HudSkillBar } from "../panels/hud/skill-types";
import { EMPTY_HUD_VIEW, IDLE_LINK, type HudDeath, type HudMapMark, type HudMapShape, type HudView } from "../panels/hud/hud-types";
import { marksOf, shownPoints, type RegionPoint } from "../panels/map/map-model";
import type { SampleState } from "./gallery-samples";
import { SAMPLE_TRACKER_PROPS } from "./gallery-quest-samples";

// 世界 HUD 样张：五种状态各一个（加载、空、正常、错误、禁用=自身倒下）。数据是写死的示例，不连世界。

const noop = (): void => undefined;
const telemetry = createBufferedTelemetry();

// 样张地图：与开发图 w01 同样的布局要素（营地石板、泥路、草地底、西侧山崖阻挡、刷怪带）。
export const SAMPLE_MAP: HudMapShape = {
  widthM: 120,
  heightM: 90,
  safeZones: [{ kind: "circle", x: 25, y: 25, r: 14 }],
  spawnAreas: [{ x: 70, y: 55, r: 12 }],
  ground: {
    defaultMaterial: "grass",
    areas: [
      { material: "stone", points: [[16, 18], [34, 16], [36, 32], [18, 34]] },
      { material: "shallow_water", points: [[92, 10], [112, 8], [114, 24], [96, 28]] },
    ],
    paths: [
      { material: "dirt", points: [[30, 28], [48, 38], [62, 50], [70, 55]], width: 3 },
      { material: "dirt", points: [[25, 32], [22, 55], [28, 80]], width: 3 },
    ],
  },
  blockers: [
    [[2, 40], [10, 40], [12, 88], [2, 88]],
    [[84, 64], [98, 62], [100, 74], [86, 76]],
  ],
};

/** 样张地图上的地点（区域地图 UI-MAP-002 的示例视图，P2-C10）：故意混进敌对玩家与未发现的稀有怪，显示层要过滤掉。 */
export const SAMPLE_REGION_POINTS: readonly RegionPoint[] = [
  { pointId: "camp", kind: "camp", x: 25, y: 25, labelKey: "loc.ui.map.sample.point.camp" },
  { pointId: "stone", kind: "waystone", x: 31, y: 20, labelKey: "loc.ui.map.sample.point.waystone" },
  { pointId: "respawn", kind: "respawn", x: 20, y: 29, labelKey: "loc.ui.map.sample.point.respawn" },
  { pointId: "exit", kind: "exit", x: 115, y: 46, labelKey: "loc.ui.map.sample.point.exit", destMapId: "w02" },
  { pointId: "quest", kind: "quest", x: 70, y: 55, labelKey: "loc.ui.map.sample.point.quest" },
  { pointId: "enemy", kind: "enemy_player", x: 58, y: 30, labelKey: "loc.ui.map.sample.point.enemy" },
  { pointId: "rare", kind: "rare_monster", x: 100, y: 80, labelKey: "loc.ui.map.sample.point.rare" },
];

/** HUD 小地图上的地点标记：营地、界碑、区域出口、任务目标（复活点与营地重合，小地图上不另画）。 */
export const SAMPLE_MAP_MARKS: readonly HudMapMark[] = marksOf(shownPoints(SAMPLE_REGION_POINTS)).filter((m) => m.kind !== "respawn");

/** 示例角色的境界节点：HUD、角色窗口、境界页的样张都用它，同一屏前后一致。 */
export const SAMPLE_ROLE_NODE = 3;

const SELF = { name: t("loc.ui.gallery.sample.role_a"), classId: "qmj", realmNode: SAMPLE_ROLE_NODE, hp: 82, hpMax: 120, mp: 36, mpMax: 60, shield: 0, alive: true, inSafeZone: false, statuses: [] } as const;
const DOTS: HudView["dots"] = [
  { x: 60, y: 45, kind: "monster" },
  { x: 70, y: 50, kind: "monster" },
  { x: 40, y: 30, kind: "player" },
];

// 目标状态（总指挥 2026-12-29）：自己的持续伤害与兽印（加亮）、别人的减速、目标自己的护盾。
const TARGET_STATUSES = [
  { statusId: "poison_dot", stacks: 2, harmful: true, category: StatusCategory.DOT, timer: { remainingS: 5, fraction: 0.5 }, mine: true },
  { statusId: "mark", stacks: 1, harmful: true, category: StatusCategory.MARK, timer: { remainingS: 12, fraction: 0.8 }, mine: true },
  { statusId: "slow", stacks: 1, harmful: true, category: StatusCategory.SLOW, timer: { remainingS: 2, fraction: 0.3 } },
  { statusId: "shield", stacks: 1, category: StatusCategory.SHIELD },
] as const;

export const SAMPLE_READY_VIEW: HudView = {
  ...EMPTY_HUD_VIEW,
  phase: "ready",
  // 方案 C 对照：两三个增益、选中一只怪做目标、门派技能 1、2 号解锁（技能栏见下方 SKILL_BAR，在 hudSample 里接上）。
  // 状态类别字形（总指挥 2026-12-29）：减速（地形，无时限）、持续伤害（倒计时）、护盾（倒计时）、门派资源（层数）。
  self: {
    ...SELF,
    statuses: [
      { statusId: "slow", stacks: 1, harmful: true, category: StatusCategory.SLOW },
      { statusId: "poison_dot", stacks: 1, harmful: true, category: StatusCategory.DOT, timer: { remainingS: 4, fraction: 0.4 } },
      { statusId: "shield", stacks: 1, category: StatusCategory.SHIELD, timer: { remainingS: 7, fraction: 0.7 } },
      { statusId: "sword_qi", stacks: 2, category: StatusCategory.SCHOOL_RESOURCE },
    ],
  },
  target: { id: "7", kind: "monster", name: "", templateId: "m101", artId: "MON_M101_DEFAULT_ART_V001", classId: "", hp: 40, hpMax: 90, shield: 0, distanceM: 6.4, statuses: TARGET_STATUSES, rank: "normal", returning: false },
  selfPos: { x: 50, y: 40 },
  dots: DOTS,
  canCycle: true,
  mapId: "w01",
  exp: { current: 376, required: 1000, full: false },
};

function viewFor(state: SampleState): HudView {
  switch (state) {
    case "ready":
      return { ...SAMPLE_READY_VIEW, skillBar: SKILL_BAR };
    case "loading":
      return EMPTY_HUD_VIEW;
    case "empty":
      return { ...SAMPLE_READY_VIEW, self: { ...SELF, inSafeZone: true }, target: null, dots: [], canCycle: false };
    case "error":
      return { ...EMPTY_HUD_VIEW, phase: "error", net: "down" };
    case "disabled":
      return { ...SAMPLE_READY_VIEW, self: { ...SELF, hp: 0, alive: false }, net: "weak", canCycle: false };
    default:
      return SAMPLE_READY_VIEW;
  }
}

export function hudSample(state: SampleState): ReactNode {
  const view = viewFor(state);
  // 正常态带任务追踪示例（P2-C08，左侧中部）与小地图地点标记（P2-C10）。
  const quest = state === "ready" ? { questTracker: SAMPLE_TRACKER_PROPS, mapMarks: SAMPLE_MAP_MARKS, onRecall: noop } : {};
  return (
    <div className="gallery-screen gallery-screen--hud">
      <Hud read={() => view} map={SAMPLE_MAP} renderIcon={(id, label, fallback) => <Icon id={id} label={label} fallback={fallback} />} onCycleTarget={noop} onCast={noop} onAimPreview={noop} onRespawn={noop} onRetryNet={noop} onBackToLogin={noop} telemetry={telemetry} now={() => 0} {...quest} />
    </div>
  );
}

const renderIcon = (id: Parameters<typeof Icon>[0]["id"], label: string, fallback?: ReactNode) => <Icon id={id} label={label} fallback={fallback} />;
const DEATH: HudDeath = { remainingSec: 0, canRespawn: true, pending: false, failure: null, pointNameKey: "loc.world.respawn.respawn_qh", killer: { kind: "monster", name: "", templateId: "m101" } };

// UI-HUD-006 死亡与复活样张：按钮的五种状态（可用、等待、成功、错误、禁用=倒计时）。
export function deathSample(state: SampleState): ReactNode {
  const death: HudDeath =
    state === "pending"
      ? { ...DEATH, pending: true }
      : state === "error"
        ? { ...DEATH, failure: t("loc.err.respawn_not_ready") }
        : state === "disabled"
          ? { ...DEATH, remainingSec: 5, canRespawn: false }
          : DEATH;
  return <DeathPanel death={death} net="ok" icon={renderIcon} onRespawn={noop} inline {...(state === "success" ? { preview: "success" as const } : {})} />;
}

// UI-HUD-005 关键提示样张：空＝被锁定，其余＝站在预警范围里。
export function dangerSample(state: SampleState): ReactNode {
  // 关键提示与失控提示（P2-A02）放在同一张样张：空=被锁定＋沉默，其余=站在预警里＋眩晕。
  return (
    <>
      <DangerPrompt danger={state === "empty" ? { kind: "targeted", remainingMs: 600 } : { kind: "area", remainingMs: 1240 }} inline />
      <ControlAlert control={state === "empty" ? { statusId: "silence", kind: "silence", remainingMs: 2400 } : { statusId: "stun", kind: "hard", remainingMs: 1240 }} icon={renderIcon} inline />
    </>
  );
}

// UI-HUD-009 网络状态样张：加载=重连中，空=正常（带延迟），正常=弱网，错误=已断开可重试，禁用=被顶号。
export function netStatusSample(state: SampleState): ReactNode {
  switch (state) {
    case "loading":
      return <NetBanner level="reconnecting" link={{ ...IDLE_LINK, attempt: 2 }} onRetry={noop} />;
    case "empty":
      return <NetBadge level="ok" link={{ ...IDLE_LINK, rttMs: 48 }} />;
    case "error":
      return <NetBanner level="down" link={{ ...IDLE_LINK, attempt: 6, canRetry: true }} onRetry={noop} />;
    case "disabled":
      return <LostDialog lost="taken-over" onBackToLogin={noop} inline />;
    default:
      return <NetBadge level="weak" link={{ ...IDLE_LINK, rttMs: 420 }} />;
  }
}

const skill = (skillId: string, slot: HudSkill["slot"], name: string, over: Partial<HudSkill> = {}): HudSkill => ({
  tip: NO_SKILL_TIP,
  skillId,
  slot,
  name,
  aimKind: "direction",
  shape: { kind: "sector", radiusM: 2.5, angleDeg: 90 },
  rangeM: 2.5,
  unlocked: true,
  cooldownLeftMs: 0,
  cooldownTotalMs: 5000,
  resourceShort: false,
  noTarget: false,
  outOfRange: false, offensive: true,
  baseCooldownMs: 5000,
  ...over,
});

const SKILL_BAR: HudSkillBar = {
  ...EMPTY_SKILL_BAR,
  skills: [
    skill("qmj_a0", "basic", t("loc.skill.qmj_a0.name"), { aimKind: "target", shape: { kind: "single" }, cooldownTotalMs: 0 }),
    skill("qmj_a1", "s1", t("loc.skill.qmj_a1.name"), { cooldownLeftMs: 2300 }),
    skill("qmj_a2", "s2", t("loc.skill.qmj_a2.name"), { shape: { kind: "dash", lengthM: 6 }, resourceShort: true }),
    skill("qmj_q2", "s3", t("loc.skill.qmj_q2.name"), { aimKind: "ground", shape: { kind: "circle", radiusM: 2.5 }, unlocked: false }),
  ],
};

// UI-HUD-003 技能区样张：加载、空（未装配）、正常（含冷却、资源不足、未解锁三种禁用）、错误（服务端拒绝与等待）、禁用（网络中断）。
export function skillBarSample(state: SampleState): ReactNode {
  const props = { phase: "ready", net: "ok", alive: true, bar: SKILL_BAR, icon: renderIcon, onCast: noop, onAim: noop } as const;
  let body: ReactNode;
  switch (state) {
    case "loading":
      body = <SkillBar {...props} phase="loading" bar={EMPTY_SKILL_BAR} />;
      break;
    case "empty":
      body = <SkillBar {...props} bar={EMPTY_SKILL_BAR} />;
      break;
    case "error":
      body = <SkillBar {...props} bar={{ ...SKILL_BAR, pendingSkillId: "qmj_a1", failure: { skillId: "qmj_a0", text: t("loc.err.skill_out_of_range"), n: 1 } }} />;
      break;
    case "disabled":
      body = <SkillBar {...props} net="down" />;
      break;
    default:
      body = <SkillBar {...props} />;
  }
  return (
    <div className="gallery-screen gallery-screen--hud">
      <div className="hud">{body}</div>
    </div>
  );
}

const SAMPLE_TIP = {
  known: true,
  description: th("loc.ui.hud.skill.tip.sample_desc"),
  damageType: "DIRECT",
  cost: { resourceId: "mp", amount: 6 },
  windupMs: 400,
  effect: th("loc.ui.hud.skill.tip.sample_effect"),
  damage: { min: 120, max: 180 },
} as const;

/** 技能悬停提示（新版式）：正常＝完整数据；加载与错误＝服务端还没有该技能的显示数据（各项“—”）；空＝没有描述与附加效果；禁用＝瞬发、无消耗、不造成伤害。 */
export function skillTipSample(state: SampleState): ReactNode {
  const full = skill("qmj_a1", "s1", t("loc.skill.qmj_a1.name"), { baseCooldownMs: 6000, tip: SAMPLE_TIP });
  const variants: Partial<Record<SampleState, HudSkill>> = {
    loading: { ...full, rangeM: Number.POSITIVE_INFINITY, tip: NO_SKILL_TIP },
    error: { ...full, rangeM: Number.POSITIVE_INFINITY, tip: NO_SKILL_TIP },
    empty: { ...full, tip: { ...SAMPLE_TIP, description: null, effect: null } },
    disabled: { ...full, rangeM: 0, tip: { ...SAMPLE_TIP, cost: null, windupMs: 0, damage: null, damageType: null } },
  };
  const shown = variants[state] ?? full;
  return (
    <Tooltip open content={<SkillTip skill={shown} />}>
      <span />
    </Tooltip>
  );
}
