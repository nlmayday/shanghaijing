// 境界与功法外壳的视图模型（P2 界面骨架，UI-REALM-001、UI-ART-001；02_requirements/06 §6、§9、§11，02_requirements/04 §2.2）。
// 修为、解锁内容、扩容节点、切换费用与是否免费、冷却到期时间、装配规则是否成立，全部由服务端视图给出；
// 客户端不算任何费用和规则，只把绝对到期时间换成剩余秒数显示，并维护“还没提交”的装配草稿。
import type { ResourceId } from "../../../assets/manifest";

export type RealmTab = "realm" | "arts";

export const REALM_SCREEN: Readonly<Record<RealmTab, string>> = {
  realm: "UI-REALM-001",
  arts: "UI-ART-001",
};

/** 下一次背包与角色仓库免费扩容：节点与各自增加的格数（服务端读解锁表给出）。 */
export interface FreeExpandView {
  readonly node: number;
  readonly bagSlots: number;
  readonly warehouseSlots: number;
}

/** 突破入口：服务端开关决定是否给出；本阶段标“临时入口”。 */
export interface BreakthroughEntry {
  readonly temporary: boolean;
}

export interface RealmView {
  readonly node: number;
  readonly cultivation: { readonly current: number; readonly needed: number };
  /** 修为是否圆满（服务端判定）。 */
  readonly full: boolean;
  /** 下一节点；已是最高境界时为空。 */
  readonly nextNode: number | null;
  /** 下一节点解锁内容（文字由服务端视图或配置文案给好）。 */
  readonly nextUnlocks: readonly string[];
  readonly nextFreeExpand: FreeExpandView | null;
  readonly breakthroughEntry: BreakthroughEntry | null;
}

export interface NodeUpAttr {
  readonly label: string;
  readonly before: number | string;
  readonly after: number | string;
}

/** 节点提升提示：属性变化与新解锁内容（服务端给出）。 */
export interface NodeUpView {
  readonly node: number;
  readonly attrs: readonly NodeUpAttr[];
  readonly unlocks: readonly string[];
}

export interface ManualNodeView {
  readonly node: number;
  readonly text: string;
  readonly unlocked: boolean;
}

export interface ManualView {
  readonly id: string;
  readonly nameKey: string;
  readonly iconId?: ResourceId;
  readonly active: boolean;
  readonly nodes: readonly ManualNodeView[];
}

/** 切换费用：是否免费与数额都由服务端给出（02_requirements/06 §11）。 */
export interface SwitchCostView {
  readonly free: boolean;
  readonly amount: number | null;
}

/** 装配槽：unlockNode 非空表示该槽尚未解锁。 */
export interface LoadoutSlot {
  readonly skillId: string | null;
  readonly unlockNode: number | null;
}

export interface SkillView {
  readonly id: string;
  readonly nameKey: string;
  readonly iconId?: ResourceId;
  /** 所属功法（核心主动没有）。 */
  readonly manualId?: string;
  /** 非空表示尚未解锁，值为解锁节点。 */
  readonly unlockNode: number | null;
  /** 冷却结束的绝对时间（毫秒）；没有冷却为空。 */
  readonly readyAtMs: number | null;
}

export interface ArtsView {
  /** 功法试修开启的节点（功法列表为空时用于首次空说明）。 */
  readonly manualUnlockNode: number;
  /** 当前境界节点；没下发时不按境界挡切换（由服务端判定）。 */
  readonly realmNode?: number;
  readonly manuals: readonly ManualView[];
  readonly switchCost: SwitchCostView;
  /** 功法切换冷却结束的绝对时间（毫秒）。 */
  readonly switchReadyAtMs: number | null;
  readonly slots: readonly LoadoutSlot[];
  readonly skills: readonly SkillView[];
  /** 服务端或校验返回的违反规则说明；为空表示可提交。 */
  readonly ruleViolation: string | null;
}

const MS_PER_S = 1000;

/** 绝对到期时间换成剩余整秒（向上取整，到期后为 0）；只用于显示。 */
export function remainingSeconds(readyAtMs: number | null, nowMs: number): number {
  if (readyAtMs === null || readyAtMs <= nowMs) return 0;
  return Math.ceil((readyAtMs - nowMs) / MS_PER_S);
}

export type SwitchBlock = "manual_locked" | "combat" | "outside_safe_zone" | "cooldown";

export interface SwitchContext {
  readonly inCombat: boolean;
  readonly outsideSafeZone: boolean;
  readonly readyAtMs: number | null;
  readonly nowMs: number;
  /** 当前境界节点与功法试修节点（manual_switch.unlock_node）；境界节点未知为空，不挡。 */
  readonly realmNode?: number | null;
  readonly unlockNode?: number;
}

/** 界面层的切换挡板：只挡界面能直接看出的情形，最终是否允许由服务端判定。 */
export function switchBlock(ctx: SwitchContext): SwitchBlock | null {
  if (ctx.realmNode !== undefined && ctx.realmNode !== null && ctx.unlockNode !== undefined && ctx.realmNode < ctx.unlockNode) return "manual_locked";
  if (ctx.inCombat) return "combat";
  if (ctx.outsideSafeZone) return "outside_safe_zone";
  if (remainingSeconds(ctx.readyAtMs, ctx.nowMs) > 0) return "cooldown";
  return null;
}

/** 把技能放进第一个空的已解锁槽；已装配或没有空槽时原样返回。 */
export function placeSkill(slots: readonly LoadoutSlot[], skillId: string): readonly LoadoutSlot[] {
  if (slots.some((s) => s.skillId === skillId)) return slots;
  const at = slots.findIndex((s) => s.skillId === null && s.unlockNode === null);
  if (at < 0) return slots;
  return slots.map((s, i) => (i === at ? { ...s, skillId } : s));
}

/** 卸下一个槽里的技能。 */
export function removeSkill(slots: readonly LoadoutSlot[], index: number): readonly LoadoutSlot[] {
  return slots.map((s, i) => (i === index ? { ...s, skillId: null } : s));
}
