// 接到物品对比的对比面板（S07）：差值与结论都来自服务端回复，这里只挑出所选穿戴位的那一条并显示。
import { useSyncExternalStore, type ReactElement } from "react";
import type { ItemCompare } from "../../../state/asset/compare";
import { ComparePanel } from "../../../ui";
import { comparePropsOf } from "./compare-props";

export interface ConnectedComparePanelProps {
  readonly store: ItemCompare;
  readonly itemId: string;
  /** 多位部位（戒指）有多条时取这个穿戴位的。 */
  readonly equipSlot: string;
  readonly statLabel: (statId: string) => string;
}

export function ConnectedComparePanel({ store, itemId, equipSlot, statLabel }: ConnectedComparePanelProps): ReactElement {
  const state = useSyncExternalStore(store.subscribe, () => store.get(itemId));
  return <ComparePanel {...comparePropsOf(state, equipSlot, statLabel)} />;
}
