// 服务端地面掉落（S01 GroundDrop）→ 世界层光柱与拾取列表用的 GroundLoot（P2-C13）。
// 只换单位（毫米 → 米、int64 → number）与枚举；归属、保护、到期、高价值、风险魂都照服务端给的事实。
import { QUALITY_ORDER, type LootCategory, type LootOwner } from "../app/panels/loot/loot-model";
import { DropKind, GroundDropOwnerKind, GroundDropState, type GroundDrop } from "../gen/shj/v1/world_loot_pb";
import type { QualityId } from "../ui/types";
import { t } from "../i18n";
import type { WorldState } from "../state/world/types";
import type { GroundLoot } from "./scene/loot-labels";

const MM_PER_M = 1000;

const KNOWN_KINDS: Readonly<Partial<Record<DropKind, LootCategory>>> = {
  [DropKind.EQUIPMENT]: "equipment",
  [DropKind.SOUL]: "soul",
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
  const expiresAt = Number(d.expiresAtUnixMs);
  const isProtected = d.state === GroundDropState.PROTECTED && protectedUntil > 0;
  return {
    dropId: d.dropId,
    templateId: d.templateId,
    name: name(d.nameKey),
    quality: qualityOf(d.qualityId),
    category: categoryOf(d.kind),
    count: Number(d.amount),
    bound: d.bound,
    owner: ownerOf(d),
    protectUntilMs: isProtected ? protectedUntil : null,
    ...(isProtected && protectedUntil >= expiresAt ? { personal: true as const } : {}),
    expiresAtMs: expiresAt,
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

/** 脚边的专属掉落（自己的、保护到消失，如 ISS-331 教学武器）的位置；教学高亮指向它。没有为 null。 */
export interface PersonalDrop {
  readonly dropId: string;
  readonly templateId: string;
  readonly x: number;
  readonly y: number;
}

export function personalDropOf(drops: readonly GroundLoot[]): PersonalDrop | null {
  const d = drops.find((x) => x.owner === "self" && x.personal === true);
  return d === undefined ? null : { dropId: d.dropId, templateId: d.templateId ?? "", x: d.xM, y: d.yM };
}

export interface PersonalDropState {
  readonly drop: PersonalDrop | null;
  /** 已拾取（正向条件）：见过的专属掉落已不在地上，且背包或暂存里确实有这件物品。 */
  readonly picked: boolean;
}

/** 记住见过的专属掉落的模板；掉落消息未到或资产视图未到时都算未拾取（总指挥 2026-12-26）。 */
export function createPersonalDropTracker(): { observe(drop: PersonalDrop | null, owns: (templateId: string) => boolean): PersonalDropState } {
  let seen = "";
  return {
    observe(drop, owns) {
      if (drop !== null) {
        if (drop.templateId !== "") seen = drop.templateId;
        return { drop, picked: false };
      }
      return { drop: null, picked: seen !== "" && owns(seen) };
    },
  };
}
