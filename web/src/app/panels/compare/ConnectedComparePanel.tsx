// 接到物品对比的对比面板（S07）：差值与结论都来自服务端回复，这里只挑出所选穿戴位的那一条并显示。
import { useSyncExternalStore, type ReactElement } from "react";
import { ErrorCode } from "../../../gen/shj/v1/errors_pb";
import { lookupCopy } from "../../../i18n";
import { errorCopyKey } from "../../../i18n/errors";
import { compareRecommendationOf, compareRowsOf, type CompareState, type ItemCompare } from "../../../state/asset/compare";
import { ComparePanel, type ComparePanelProps } from "../../../ui";

export interface ConnectedComparePanelProps {
  readonly store: ItemCompare;
  readonly itemId: string;
  /** 多位部位（戒指）有多条时取这个穿戴位的。 */
  readonly equipSlot: string;
  readonly statLabel: (statId: string) => string;
}

function propsOf(state: CompareState, equipSlot: string, statLabel: (id: string) => string): ComparePanelProps {
  if (state.phase === "loading") return { view: "loading" };
  if (state.phase === "error") return { view: "error", errorText: lookupCopy(errorCopyKey(ErrorCode.UNAVAILABLE)) };
  const { reply } = state;
  if (!reply.equippable) return { view: "disabled", disabledReason: lookupCopy(errorCopyKey(reply.blockErrorCode)) };
  const entry = reply.entries.find((e) => e.equipSlot === equipSlot);
  if (entry === undefined) return { view: "empty", emptyText: lookupCopy("loc.ui.compare.no_diff") };
  return { view: "ready", rows: compareRowsOf(entry, statLabel), recommendation: compareRecommendationOf(entry.verdict) };
}

export function ConnectedComparePanel({ store, itemId, equipSlot, statLabel }: ConnectedComparePanelProps): ReactElement {
  const state = useSyncExternalStore(store.subscribe, () => store.get(itemId));
  return <ComparePanel {...propsOf(state, equipSlot, statLabel)} />;
}
