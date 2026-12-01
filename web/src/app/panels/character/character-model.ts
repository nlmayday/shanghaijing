// 角色总览外壳的视图模型（P2 界面骨架，UI-CHAR-001）。属性的有效值、上限、溢出全部由服务端给出
// （02_requirements/05 §10.5：客户端不判断上限）；P2-C04 接服务端属性面板后由它填充。
import type { QualityId } from "../../../ui";

/** 八个装备部位，顺序同 data/config/item/slots.yaml。 */
export const EQUIP_SLOTS = ["weapon", "robe", "crown", "bracer", "boots", "necklace", "ring", "pendant"] as const;
export type EquipSlot = (typeof EQUIP_SLOTS)[number];

export interface EquippedItem {
  readonly instanceId: string;
  readonly name: string;
  readonly quality: QualityId;
  readonly bound: boolean;
  readonly locked: boolean;
}

/** 外壳阶段先列基础面板的几项；P2-C04 按服务端属性面板合同补全。 */
export type AttrId = "hp_max" | "mp_max" | "attack" | "defense" | "crit_rate" | "crit_damage";

export interface AttrRow {
  readonly id: AttrId;
  readonly effective: number;
  /** 没有上限的属性为 null。 */
  readonly cap: number | null;
  /** 被上限截断、不生效的部分（来源明细里显示为溢出行）。 */
  readonly overflow: number;
  /** flat 为整数原值；bps 为万分比，显示成百分数。 */
  readonly unit: "flat" | "bps";
}

export interface CharacterView {
  readonly name: string;
  readonly classId: string;
  readonly realmNode: number;
  readonly equipped: Partial<Record<EquipSlot, EquippedItem>>;
  readonly attrs: readonly AttrRow[];
}

const BPS_PER_PERCENT = 100;

/** 只做显示格式（万分比转百分数、保留一位），不做任何公式。 */
export function formatAttr(value: number, unit: AttrRow["unit"]): string {
  return unit === "bps" ? `${(value / BPS_PER_PERCENT).toFixed(1)}%` : String(value);
}
