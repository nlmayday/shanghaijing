// 物品提示视图（P2-C02）：把服务端的装备实例视图映射成 ItemTooltip 的入参。
// 属性值、词条值都是服务端算好的（display_stats、affixes），这里只做显示格式；文案与名称由调用方目录给出。
import type { ItemInstanceView } from "../../gen/shj/v1/asset_pb";
import { Binding } from "../../gen/shj/v1/asset_types_pb";
import { realmNodeLabel } from "../../i18n/realm";
import type { ItemDetailView, QualityId } from "../../ui";
import { formatAttr } from "./character/character-model";

export interface ItemDetailCatalog {
  readonly name: (nameKey: string) => string;
  readonly statLabel: (statId: string) => string;
  readonly affixLabel: (affixId: string) => string;
  readonly tierText: (tier: number) => string;
  readonly aptitudeText: (bandId: string) => string;
  readonly sourceText: (i: ItemInstanceView) => string;
  /** 部位名；查不到返回 null（不显示那一行）。不给按查不到。 */
  readonly slotText?: (slotId: string) => string | null;
  /** 套装名、唯一组名；查不到返回 null。 */
  readonly setText?: (setId: string) => string | null;
  readonly uniqueText?: (uniqueId: string) => string | null;
}

/** 有 ID 且查得到名字才给。 */
const named = (id: string, lookup: ((id: string) => string | null) | undefined): string | undefined => (id === "" ? undefined : (lookup?.(id) ?? undefined));

const QUALITY_IDS: readonly QualityId[] = ["fan", "ling", "bao", "xian", "shen"];
const isQuality = (id: string): id is QualityId => (QUALITY_IDS as readonly string[]).includes(id);
const BPS_SUFFIX = /_bps$/iu;
/**
 * 存储为整数点数（或毫米/秒）的属性（02_requirements/05 §2.1 “存储”列）；其余正式属性都是万分比。
 * 装备基础轴 ATTACK、DEFENSE、HP 也是点数。只决定显示单位，不参与任何计算。
 */
const FLAT_STATS: ReadonlySet<string> = new Set(["HP_MAX", "MP_MAX", "ATK_MIN", "ATK_MAX", "ATK_AVG", "DEF", "MOVE_SPEED", "FLAT_PEN", "FLAT_ARMOR_BREAK", "ATTACK", "DEFENSE", "HP"]);

/** 属性的显示单位：点数或万分比。没登记的 ID 带 _bps 后缀按万分比，否则按点数。 */
export function statUnit(statId: string): "flat" | "bps" {
  if (BPS_SUFFIX.test(statId)) return "bps";
  if (FLAT_STATS.has(statId) || !/^[A-Z_]+$/u.test(statId)) return "flat";
  return "bps";
}

/** 物品提示的基础属性只写这件装备的贡献“+N”（总指挥 2026-12-15 裁定），区间只在角色面板出现。 */
const valueText = (statId: string, value: bigint): string => `${value < 0n ? "" : "+"}${formatAttr(Number(value), statUnit(statId))}`;

export function itemDetailOf(i: ItemInstanceView, catalog: ItemDetailCatalog): ItemDetailView {
  return {
    name: catalog.name(i.nameKey),
    quality: isQuality(i.qualityId) ? i.qualityId : "fan",
    aptitudeText: i.aptitudeBandId === "" ? undefined : catalog.aptitudeText(i.aptitudeBandId),
    // 基础属性只列底材（base_stats），词条逐条写自己加的属性与数值，同一属性不在两处重复（总指挥 2026-12-16）。
    baseStats: i.baseStats.map((s) => ({ label: catalog.statLabel(s.statId), value: valueText(s.statId, s.value) })),
    affixes: i.affixes.map((a) => (a.statId === "" ? { label: catalog.affixLabel(a.affixId), tierText: catalog.tierText(a.tier) } : { label: catalog.statLabel(a.statId), value: valueText(a.statId, a.value), tierText: catalog.tierText(a.tier) })),
    sourceText: catalog.sourceText(i),
    bound: i.binding === Binding.CHARACTER || i.binding === Binding.ACCOUNT,
    realmText: i.node > 0 ? realmNodeLabel(i.node) : undefined,
    slotText: named(i.slotId, catalog.slotText),
    enhanceLevel: i.enhanceLevel > 0 ? i.enhanceLevel : undefined,
    setText: named(i.setId, catalog.setText),
    uniqueText: named(i.uniqueId, catalog.uniqueText),
    locked: i.locked,
    testMarked: i.testMarked,
  };
}
