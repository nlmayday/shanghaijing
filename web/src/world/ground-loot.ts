// 服务端地面掉落（S01 GroundDrop）→ 世界层光柱与拾取列表用的 GroundLoot（P2-C13）。
// 只换单位（毫米 → 米、int64 → number）与枚举；归属、保护、到期、高价值、风险魂都照服务端给的事实。
import { QUALITY_ORDER, type LootCategory, type LootOwner } from "../app/panels/loot/loot-model";
import { DropKind, GroundDropOwnerKind, GroundDropState, type GroundDrop } from "../gen/shj/v1/world_loot_pb";
import type { QualityId } from "../ui/types";
import { t } from "../i18n";
import type { WorldState } from "../state/world/types";
import type { GroundLoot } from "./scene/loot-labels";

const MM_PER_M = 1000;

/**
 * 兽魂：总指挥 2026-12-09 裁决在 DropKind 末尾追加 SOUL（值 5），proto 改动排在后端 B12 之后。
 * 生成代码有了 DropKind.SOUL 后把这里换成它。
 */
const DROP_KIND_SOUL = 5 as DropKind;

const KNOWN_KINDS: Readonly<Partial<Record<DropKind, LootCategory>>> = {
  [DropKind.EQUIPMENT]: "equipment",
  [DROP_KIND_SOUL]: "soul",
  [DropKind.MATERIAL]: "material",
  [DropKind.CONSUMABLE]: "material",
  [DropKind.QUEST_ITEM]: "material",
};

let unknownKindSink: (kind: number) => void = (kind) => console.warn(`[loot] unknown drop kind ${kind}`);
const reportedKinds = new Set<number>();

/** 测试用：替换“认不得的掉落种类”的上报去处。 */
export function setUnknownDropKindSink(sink: (kind: number) => void): void {
  unknownKindSink = sink;
  reportedKinds.clear();
}

/** 认不得的种类（含未指定）按材料显示与自动拾取，每种值只报一次。 */
function categoryOf(kind: DropKind): LootCategory {
  const known = KNOWN_KINDS[kind];
  if (known !== undefined) return known;
  if (!reportedKinds.has(kind)) {
    reportedKinds.add(kind);
    unknownKindSink(kind);
  }
  return "material";
}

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
    ...(d.expiryWarningLeadMs > 0 ? { warnLeadMs: d.expiryWarningLeadMs } : {}),
    xM: (d.position?.xMm ?? 0) / MM_PER_M,
    yM: (d.position?.yMm ?? 0) / MM_PER_M,
  };
}

/** 名称拿不到（空或目录回退成原键）时与背包同样写“未鉴定物品”，不显示原键。 */
function displayName(nameKey: string, name: (nameKey: string) => string): string {
  const n = nameKey === "" ? "" : name(nameKey);
  return n === "" || n === nameKey ? t("loc.ui.item.unnamed_name") : n;
}

/** 世界状态里当前地图的地面掉落，全部换成 GroundLoot（世界层光柱与拾取列表共用）。 */
export function readGroundLoot(state: Pick<WorldState, "groundDrops">, name: (nameKey: string) => string): readonly GroundLoot[] {
  return [...state.groundDrops.values()].map((d) => groundLootFrom(d, (k) => displayName(k, name)));
}

/** 世界层每帧都读：掉落表（状态层整体替换）没变时返回上一份结果，不重复换算。 */
export function groundLootReader(get: () => Pick<WorldState, "groundDrops">, name: (nameKey: string) => string): () => readonly GroundLoot[] {
  let lastDrops: WorldState["groundDrops"] | null = null;
  let last: readonly GroundLoot[] = [];
  return () => {
    const drops = get().groundDrops;
    if (drops !== lastDrops) {
      lastDrops = drops;
      last = readGroundLoot({ groundDrops: drops }, name);
    }
    return last;
  };
}
