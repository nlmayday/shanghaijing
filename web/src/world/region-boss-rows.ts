// 世界状态里的妖王刷新窗口（P2-C15，服务端 RegionBossWindow，按池 ID）→ 地图窗口区域页的行。只有状态与时间窗，没有位置。
import { RegionBossState } from "../gen/shj/v1/world_loot_pb";
import type { RegionBossRow } from "../app/panels/map/map-model";
import type { RegionBossWindowView } from "../state/world/types";

const STATES: Readonly<Partial<Record<RegionBossState, RegionBossRow["state"]>>> = {
  [RegionBossState.ALIVE]: "alive",
  [RegionBossState.RESPAWNING]: "respawning",
};

/** 按池 ID 排序；状态未知的不显示；还没有世界状态时为空。 */
export function regionBossRowsOf(windows: ReadonlyMap<string, RegionBossWindowView> | undefined): readonly RegionBossRow[] {
  if (windows === undefined) return [];
  const rows: RegionBossRow[] = [];
  for (const w of windows.values()) {
    const state = STATES[w.state];
    if (state !== undefined) rows.push({ poolId: w.poolId, nameKey: w.nameKey, state, opensAtMs: w.opensAtUnixMs, closesAtMs: w.closesAtUnixMs });
  }
  return rows.sort((a, b) => a.poolId.localeCompare(b.poolId));
}
