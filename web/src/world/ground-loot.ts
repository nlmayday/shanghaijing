// 服务端地面掉落（S01 GroundDrop）→ 世界层光柱与拾取列表用的 GroundLoot（P2-C13）。
// 只换单位（毫米 → 米、int64 → number）与枚举；归属、保护、到期、高价值、风险魂都照服务端给的事实。
import { QUALITY_ORDER, type LootCategory, type LootOwner } from "../app/panels/loot/loot-model";
import { DropKind, GroundDropOwnerKind, GroundDropState, type GroundDrop } from "../gen/shj/v1/world_loot_pb";
import type { QualityId } from "../ui/types";
import type { GroundLoot } from "./scene/loot-labels";

const MM_PER_M = 1000;

/** 协议的掉落种类没有兽魂（待合同）；装备以外都按材料显示与自动拾取。 */
const categoryOf = (kind: DropKind): LootCategory => (kind === DropKind.EQUIPMENT ? "equipment" : "material");

const qualityOf = (id: string): QualityId => QUALITY_ORDER.find((q) => q === id) ?? "fan";

function ownerOf(d: GroundDrop): LootOwner {
  if (d.ownedByYou) return "self";
  if (d.state === GroundDropState.PUBLIC) return "none";
  const kind = d.owner?.kind ?? GroundDropOwnerKind.NONE;
  return kind === GroundDropOwnerKind.ENTITY || kind === GroundDropOwnerKind.PARTY ? "other" : "none";
}

export function groundLootFrom(d: GroundDrop, name: (nameKey: string) => string): GroundLoot {
  const protectedUntil = Number(d.protectedUntilUnixMs);
  return {
    dropId: d.dropId,
    name: name(d.nameKey),
    quality: qualityOf(d.qualityId),
    category: categoryOf(d.kind),
    count: Number(d.amount),
    bound: d.bound,
    owner: ownerOf(d),
    protectUntilMs: d.state === GroundDropState.PROTECTED && protectedUntil > 0 ? protectedUntil : null,
    expiresAtMs: Number(d.expiresAtUnixMs),
    highValue: d.highValue,
    riskSoul: d.riskSoul,
    xM: (d.position?.xMm ?? 0) / MM_PER_M,
    yM: (d.position?.yMm ?? 0) / MM_PER_M,
  };
}
