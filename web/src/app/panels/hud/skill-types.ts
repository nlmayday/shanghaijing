// 技能区（UI-HUD-003，P1-C10）的展示数据与交互意图。全是普通数据：由世界侧从状态层取出后交给 HUD，
// HUD 自己不引用状态层、协议与 PixiJS。冷却只有服务端下发的到期时刻换成的剩余毫秒，客户端不算冷却与伤害。

/** PC 技能栏（P1-C18）：普攻加 1–8 号技能位；本阶段 1–3 号是门派主动，其余为锁定空槽（药品与神通位以后放进来）。 */
export type SkillSlot = "basic" | "s1" | "s2" | "s3" | "s4" | "s5" | "s6" | "s7" | "s8";

/** 技能怎样指向：点选目标、朝一个方向、落在地面一点、以自己为中心。 */
export type SkillAimKind = "target" | "direction" | "ground" | "self";

/** 指向预览的形状，尺寸取服务端下发的技能数据（米、度）。 */
export type SkillShape =
  | { readonly kind: "single" }
  | { readonly kind: "circle"; readonly radiusM: number }
  | { readonly kind: "sector"; readonly radiusM: number; readonly angleDeg: number }
  | { readonly kind: "rect"; readonly lengthM: number; readonly widthM: number }
  /** 直线位移（突进）：沿方向走 lengthM。 */
  | { readonly kind: "dash"; readonly lengthM: number };

/** 技能提示的内容（服务端下发值，已过文案表的文字）；为空的项提示里显示“—”或不显示。 */
export interface SkillTipInfo {
  /** 服务端有没有该技能的显示数据；没有时各项都按未知显示。 */
  readonly known: boolean;
  readonly description: string | null;
  /** 伤害类型原值（配置 damage_type）；不造成伤害为 null。 */
  readonly damageType: string | null;
  /** 耗费；为 0 时为 null。 */
  readonly cost: { readonly resourceId: string; readonly amount: number } | null;
  /** 前摇（毫秒），0 为瞬发；未知为 null。 */
  readonly windupMs: number | null;
  readonly effect: string | null;
  /** 预计单次伤害（服务端按当前属性算出）；不造成直接伤害为 null。 */
  readonly damage: { readonly min: number; readonly max: number } | null;
  /** 施放条件（已过文案表）；met 为 null 表示没选目标、不判。没有条件可省略。 */
  readonly conditions?: readonly { readonly text: string; readonly met: boolean | null }[];
}

/** 没有提示数据（服务端没下发该技能）：各项未知。 */
export const NO_SKILL_TIP: SkillTipInfo = { known: false, description: null, damageType: null, cost: null, windupMs: null, effect: null, damage: null };

export interface HudSkill {
  readonly skillId: string;
  readonly slot: SkillSlot;
  /** 已过文案表的技能名。 */
  readonly name: string;
  readonly aimKind: SkillAimKind;
  readonly shape: SkillShape;
  /** 施放距离（米）；以自己为中心的技能为 0。 */
  readonly rangeM: number;
  readonly unlocked: boolean;
  /** 冷却还剩多少毫秒（服务端到期时刻减服务端时钟估计，按 100 毫秒取整）；0 为就绪。 */
  readonly cooldownLeftMs: number;
  readonly cooldownTotalMs: number;
  /** 基础冷却（服务端下发的显示值，悬停提示用）。 */
  readonly baseCooldownMs: number;
  /** 灵力或门派资源不够（只是提示，最终由服务端判定）。 */
  readonly resourceShort: boolean;
  /** 单体技能需要目标，而当前没有选中目标。 */
  readonly noTarget: boolean;
  /** 目标超出施放距离（提示用，最终由服务端判定）。 */
  readonly outOfRange: boolean;
  /** 攻击技能（服务端口径），安全区内禁用。 */
  readonly offensive: boolean;
  readonly tip: SkillTipInfo;
  /** 二段释放窗口还剩多少毫秒（P2-C12，按 100 毫秒取整）；不给或 0 为窗口没开。 */
  readonly recastLeftMs?: number;
  /** 二段释放窗口总长（毫秒），画进度用。 */
  readonly recastTotalMs?: number;
  /** 条件技能没满足时的原因（世界侧按状态名表拼好的文案，P2-C12）；满足或没有条件不给。 */
  readonly conditionReason?: string | null;
  /** 没有目标的细分原因（P2-C12 目标规则）：友方技能缺友方目标、敌方技能选中了友方。不给按“请先选中目标”。 */
  readonly targetBlock?: "need_ally" | "need_enemy";
}

/** 服务端拒绝一次施放后的原因（已是玩家文案）；n 每次递增，同样的原因再来一次也要重新显示。 */
export interface SkillFailure {
  readonly skillId: string;
  readonly text: string;
  readonly n: number;
}

export interface HudSkillBar {
  readonly skills: readonly HudSkill[];
  /** 自己正在前摇或后摇（动作锁定）。 */
  readonly casting: boolean;
  /** 已提交、还没收到服务端结果的技能；没有为空。 */
  readonly pendingSkillId: string | null;
  readonly failure: SkillFailure | null;
}

export const EMPTY_SKILL_BAR: HudSkillBar = { skills: [], casting: false, pendingSkillId: null, failure: null };

/** 技能键的状态，每种禁用状态都带原因文案。 */
export type SkillKeyKind =
  | "ready"
  /** 二段释放窗口开着，可以再按一次（P2-C12）。 */
  | "recast"
  | "condition"
  | "controlled"
  | "pending"
  | "cooldown"
  | "no-resource"
  | "out-of-range"
  | "no-target"
  | "action-locked"
  | "locked"
  | "net-locked"
  | "dead"
  | "safe-zone";

export interface SkillKeyState {
  readonly kind: SkillKeyKind;
  /** 不可用时的原因；ready 与 pending 没有；recast 写剩余秒数。 */
  readonly reason?: string;
}

/** 玩家的施放操作：点一下（默认指向）或拖出指向后松手（屏幕像素向量与满程比例，由世界侧换成世界方向）。 */
export type SkillAimInput =
  | { readonly kind: "quick" }
  | { readonly kind: "drag"; readonly dxPx: number; readonly dyPx: number; readonly lengthPx: number; readonly fraction: number };

export interface SkillCast {
  readonly skillId: string;
  readonly aim: SkillAimInput;
}

/** 指向期间给世界层画预览用；cancel 为真表示手指在取消区上，预览应消失。 */
export interface AimPreview {
  readonly skillId: string;
  readonly dxPx: number;
  readonly dyPx: number;
  readonly lengthPx: number;
  /** 拖拽长度占满程的比例（0 到 1，已按 HUD 缩放换算）。 */
  readonly fraction: number;
  readonly cancel: boolean;
}
