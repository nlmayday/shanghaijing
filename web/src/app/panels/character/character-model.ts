// 角色总览外壳的视图模型（P2 界面骨架，UI-CHAR-001）。属性的有效值、上限、溢出全部由服务端给出
// （02_requirements/05 §10.5：客户端不判断上限）；P2-C04 接服务端属性面板后由它填充。
import type { ResourceId } from "../../../assets/manifest";
import type { ItemDetailView, QualityId } from "../../../ui";

/** 八个装备部位，顺序同 data/config/item/slots.yaml。 */
export const EQUIP_SLOTS = ["weapon", "robe", "crown", "bracer", "boots", "necklace", "ring", "pendant"] as const;
export type EquipSlot = (typeof EQUIP_SLOTS)[number];

/** 立绘两侧各四个槽：左侧武器、道袍、头冠、护腕，右侧靴子、项链、戒指、玉佩。 */
export const SLOT_SIDES: readonly { readonly side: "left" | "right"; readonly slots: readonly EquipSlot[] }[] = [
  { side: "left", slots: EQUIP_SLOTS.slice(0, 4) },
  { side: "right", slots: EQUIP_SLOTS.slice(4) },
];

export interface EquippedItem {
  readonly instanceId: string;
  readonly name: string;
  readonly quality: QualityId;
  readonly bound: boolean;
  readonly locked: boolean;
  /** 服务端标为待处理（有进行中的命令）：格子显示待处理角标。 */
  readonly pending?: boolean;
  /** 装备图标的资源 ID（由装备模板配置给出）；没有时只显示品阶框。 */
  readonly iconId?: ResourceId;
  /** 完整详情（基础属性、词条与档位、资质、来源、境界，取自服务端视图，P2-C02 接线）；没有时只显示名称、品阶与绑定。 */
  readonly detail?: ItemDetailView;
}

/** 外壳阶段先列基础面板的几项；P2-C04 按服务端属性面板合同补全。 */
export type AttrId = "hp_max" | "mp_max" | "attack" | "defense" | "crit_rate" | "crit_damage";

export interface AttrRow {
  readonly id: AttrId;
  readonly effective: number;
  /** 区间属性（攻击）的上端；有它时 effective 是下端，显示成“下–上”。 */
  readonly max?: number;
  /** 没有上限的属性为 null。 */
  readonly cap: number | null;
  /** 被上限截断、不生效的部分（来源明细里显示为溢出行）。 */
  readonly overflow: number;
  /** flat 为整数原值；bps 为万分比，显示成百分数。 */
  readonly unit: "flat" | "bps";
  /** 战斗上限（再计入临时技能、条件套装等）；服务端不设时没有。 */
  readonly combatCap?: number | null;
  /** 来源明细（UI-CHAR-002，服务端 AttributeDetailView）；没有明细时不给。 */
  readonly sources?: readonly AttrSource[];
}

/** 来源分组，同服务端 AttributeSourceGroup；不认识的值按 other。 */
export type AttrSourceGroup = "base" | "equipment" | "manual" | "soul" | "realm" | "set" | "temporary" | "other";

/** 服务端“其他”分组里的规则差额行（后端 2026-12-25：rule:attack_spread、rule:stat_floor、gm；ISS-323 方案 C 加 rule:stat_cap 上限截断）。 */
export type AttrSourceRule = "attack_spread" | "stat_cap" | "stat_floor" | "gm";

export interface AttrSource {
  readonly group: AttrSourceGroup;
  /** 能叫出名字的来源（装备显示物品名）；其余为 null，界面只写分组名。 */
  readonly name: string | null;
  readonly effective: number;
  /** 区间属性（攻击）的上端。 */
  readonly max?: number;
  /** 本来源被上限截断的部分。 */
  readonly overflow: number;
  /** 上限口径版本；空串表示服务端没给。内部编号，界面不显示。 */
  readonly capVersion: string;
  /** “其他”里认得出的规则行：攻击区间派生、保底补足、GM 调整。 */
  readonly rule?: AttrSourceRule;
}

/** 基础六项以外的属性（巡检 2026-12-29）：服务端原值；mm_s 是毫米每秒（显示成米每秒）。 */
export interface SecondaryStat {
  readonly statId: string;
  readonly value: number;
  readonly unit: "flat" | "bps" | "mm_s";
}

export interface SecondaryGroup {
  readonly id: "offense" | "defense" | "other";
  readonly stats: readonly SecondaryStat[];
}

export interface CharacterView {
  readonly name: string;
  readonly classId: string;
  readonly realmNode: number;
  readonly equipped: Partial<Record<EquipSlot, EquippedItem>>;
  readonly attrs: readonly AttrRow[];
  /** 二级属性分组；没有时不显示。 */
  readonly secondary?: readonly SecondaryGroup[];
}

const BPS_PER_PERCENT = 100;

/** 只做显示格式（万分比转百分数、保留一位），不做任何公式。 */
export function formatAttr(value: number, unit: AttrRow["unit"]): string {
  return unit === "bps" ? `${(value / BPS_PER_PERCENT).toFixed(1)}%` : String(value);
}
