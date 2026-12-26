// 服务端对比回复 → 对比面板的显示状态（S07）：差值与结论都来自服务端，这里只挑出所选穿戴位的那一条。
import { ErrorCode } from "../../../gen/shj/v1/errors_pb";
import { lookupCopy } from "../../../i18n";
import { errorCopyKey } from "../../../i18n/errors";
import { compareRecommendationOf, compareRowsOf, type CompareState } from "../../../state/asset/compare";
import type { ComparePanelProps } from "../../../ui";

export function comparePropsOf(state: CompareState, equipSlot: string, statLabel: (id: string) => string): ComparePanelProps {
  if (state.phase === "loading") return { view: "loading" };
  if (state.phase === "error") return { view: "error", errorText: lookupCopy(errorCopyKey(ErrorCode.UNAVAILABLE)) };
  const { reply } = state;
  if (!reply.equippable) return { view: "disabled", disabledReason: lookupCopy(errorCopyKey(reply.blockErrorCode)) };
  const entry = reply.entries.find((e) => e.equipSlot === equipSlot);
  if (entry === undefined) return { view: "empty", emptyText: lookupCopy("loc.ui.compare.no_diff") };
  return { view: "ready", rows: compareRowsOf(entry, statLabel), recommendation: compareRecommendationOf(entry.verdict) };
}
