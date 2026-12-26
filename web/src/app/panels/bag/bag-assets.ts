// 背包视图（UI-BAG-001）给窗口用的入口：bag-items.ts 的核心加上物品提示（item-tip）。世界包只引 bag-items.ts，不带提示生成。
import type { ContainerKind } from "../../../gen/shj/v1/asset_types_pb";
import type { AssetState } from "../../../state/asset/view";
import { instanceTipOf, stackTipOf } from "../item-tip";
import { bagViewFromAssets as bagCore, containerViewFromAssets as containerCore, type BagCatalog, type ItemTips } from "./bag-items";
import type { BagView } from "./bag-model";

export { iconOf, instanceNameKey, isBound, qualityOf, type BagCatalog, type ItemTips } from "./bag-items";

export const ITEM_TIPS: ItemTips = { instance: instanceTipOf, stack: stackTipOf };

/** 一个容器（背包、仓库）的视图，带物品提示；还没有该容器的快照时为 null（窗口显示加载中）。 */
export function containerViewFromAssets(assets: AssetState, kind: ContainerKind, catalog: BagCatalog, isBusy: (id: string) => boolean): BagView | null {
  return containerCore(assets, kind, catalog, isBusy, ITEM_TIPS);
}

export const bagViewFromAssets = (assets: AssetState, catalog: BagCatalog, isBusy: (id: string) => boolean, tips: ItemTips = ITEM_TIPS): BagView | null => bagCore(assets, catalog, isBusy, tips);
