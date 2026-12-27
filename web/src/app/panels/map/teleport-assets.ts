// 传送目的地视图 → 传送确认框的数据（P2-C10，S07 asset_views.proto；24 §6）。纯函数。
// 费用、风险、禁止原因都原样取服务端视图（禁止原因服务端已按优先级合并，未发现时必为 NOT_DISCOVERED）。
import { TeleportBlockReason, type TeleportDestinationsView } from "../../../gen/shj/v1/asset_views_pb";
import { MAP_RISKS, type MapRisk, type TeleportBlock, type TeleportOffer } from "./map-model";

export interface TeleportRow {
  readonly destinationId: string;
  /** 传送命令的期望价与币种（原样取视图）。 */
  readonly cost: bigint;
  readonly currencyId: string;
  /** 现在能否传送；null 为可以。 */
  readonly block: TeleportBlock | null;
  readonly offer: TeleportOffer;
}

const BLOCKS: Readonly<Partial<Record<TeleportBlockReason, TeleportBlock>>> = {
  [TeleportBlockReason.NOT_DISCOVERED]: "undiscovered",
  [TeleportBlockReason.IN_COMBAT]: "combat",
  [TeleportBlockReason.RED_NAME]: "pk_limited",
  [TeleportBlockReason.GRAY_NAME]: "pk_limited",
  [TeleportBlockReason.CAVE]: "cave",
  [TeleportBlockReason.EXTRACTING]: "evacuating",
  [TeleportBlockReason.CARRYING_SETTLEMENT_LOOT]: "pending_loot",
  [TeleportBlockReason.MATCH]: "event",
  [TeleportBlockReason.ESCORT]: "escort",
  [TeleportBlockReason.TRADE]: "trade",
  [TeleportBlockReason.MAP_CLOSING]: "map_closing",
  [TeleportBlockReason.NOT_OPEN]: "not_open",
};

/** 只有 NONE 算能传（总指挥 2026-12-27）：未填与客户端不认得的原因一律按“暂时不能传送”挡住。 */
export function teleportBlockFrom(reason: TeleportBlockReason): TeleportBlock | null {
  if (reason === TeleportBlockReason.NONE) return null;
  return BLOCKS[reason] ?? "unavailable";
}

/** 风险等级配置行 ID 换成界面的风险档：认得的档名直接用，或以“_档名”结尾；认不得的按野外。 */
export function riskOf(riskId: string): MapRisk {
  return MAP_RISKS.find((r) => riskId === r || riskId.endsWith(`_${r}`)) ?? "field";
}

export function teleportRowsOf(view: TeleportDestinationsView): readonly TeleportRow[] {
  return view.destinations.map((d) => ({
    destinationId: d.destinationId,
    cost: d.cost,
    currencyId: d.currencyId,
    block: teleportBlockFrom(d.blockReason),
    offer: { campId: d.destinationId, destNameKey: d.nameKey, costLingshi: Number(d.cost), risk: riskOf(d.riskId), discovered: d.discovered },
  }));
}
