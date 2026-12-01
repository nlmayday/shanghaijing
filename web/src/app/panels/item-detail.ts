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
}

const QUALITY_IDS: readonly QualityId[] = ["fan", "ling", "bao", "xian", "shen"];
const isQuality = (id: string): id is QualityId => (QUALITY_IDS as readonly string[]).includes(id);
const BPS_SUFFIX = /_bps$/iu;

const valueText = (statId: string, value: bigint): string => formatAttr(Number(value), BPS_SUFFIX.test(statId) ? "bps" : "flat");

export function itemDetailOf(i: ItemInstanceView, catalog: ItemDetailCatalog): ItemDetailView {
  return {
    name: catalog.name(i.nameKey),
    quality: isQuality(i.qualityId) ? i.qualityId : "fan",
    aptitudeText: i.aptitudeBandId === "" ? undefined : catalog.aptitudeText(i.aptitudeBandId),
    baseStats: i.displayStats.map((s) => ({ label: catalog.statLabel(s.statId), value: valueText(s.statId, s.value) })),
    affixes: i.affixes.map((a) => ({ label: catalog.affixLabel(a.affixId), tierText: catalog.tierText(a.tier) })),
    sourceText: catalog.sourceText(i),
    bound: i.binding === Binding.CHARACTER || i.binding === Binding.ACCOUNT,
    realmText: i.node > 0 ? realmNodeLabel(i.node) : undefined,
  };
}
