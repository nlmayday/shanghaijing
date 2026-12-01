// 奖励暂存视图（P2-C03，UI-MAIL-002）：取自资产视图的 PendingClaimView，只搬运来源与内容，不计算。
import type { AssetState } from "../../../state/asset/view";
import type { BagCatalog } from "./bag-assets";

export interface StagingGrant {
  readonly name: string;
  readonly amount: string;
  readonly bound: boolean;
}
export interface StagingEntry {
  readonly id: string;
  readonly source: string;
  readonly grants: readonly StagingGrant[];
}
export interface StagingView {
  readonly entries: readonly StagingEntry[];
}

/** 没有暂存视图或没有条目时为 null（不显示这一区）。 */
export function stagingViewFromAssets(assets: AssetState, catalog: BagCatalog): StagingView | null {
  const claims = assets.pendingClaims;
  if (claims === null || claims.entries.length === 0) return null;
  return {
    entries: claims.entries.map((e) => ({
      id: e.pendingClaimId,
      source: catalog.name(e.sourceNameKey),
      grants: e.grants.map((g) => ({ name: catalog.name(g.nameKey), amount: String(g.amount), bound: g.bound })),
    })),
  };
}
