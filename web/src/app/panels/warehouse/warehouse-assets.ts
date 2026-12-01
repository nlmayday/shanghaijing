// 仓库视图由资产状态层填充（P2-C05，UI-WH-001、UI-WH-002）：只搬运服务端视图里的字段，不计算容量或数量。
// “不可存入”：协议没有专门字段，按服务端绑定字段（角色绑定）标记；最终是否成立仍由服务端判（WAREHOUSE_BINDING_FORBIDDEN）。
import { Binding, ContainerKind } from "../../../gen/shj/v1/asset_types_pb";
import type { AssetState } from "../../../state/asset/view";
import { containerViewFromAssets, type BagCatalog } from "../bag/bag-assets";
import type { WarehouseItem, WarehouseKind, WarehouseView } from "./warehouse-model";

export interface WarehouseViews {
  readonly warehouse: WarehouseView;
  readonly bag: WarehouseView;
}

export const WAREHOUSE_CONTAINER: Readonly<Record<WarehouseKind, ContainerKind>> = {
  character: ContainerKind.CHAR_WAREHOUSE,
  account: ContainerKind.ACCOUNT_WAREHOUSE,
};

function withBinding(assets: AssetState, items: readonly WarehouseItem[]): WarehouseItem[] {
  return items.map((i) => {
    const binding = (assets.items.get(i.instanceId) ?? assets.stacks.get(i.instanceId))?.binding;
    return { ...i, characterBound: binding === Binding.CHARACTER };
  });
}

/** 仓库页的两侧视图；仓库或背包的快照还没到时为 null（窗口显示加载中）。 */
export function warehouseViewsFromAssets(assets: AssetState, kind: WarehouseKind, catalog: BagCatalog, isBusy: (id: string) => boolean): WarehouseViews | null {
  const wh = containerViewFromAssets(assets, WAREHOUSE_CONTAINER[kind], catalog, isBusy);
  const bag = containerViewFromAssets(assets, ContainerKind.BAG, catalog, isBusy);
  if (wh === null || bag === null) return null;
  return { warehouse: { ...wh, items: withBinding(assets, wh.items) }, bag: { ...bag, items: withBinding(assets, bag.items) } };
}
