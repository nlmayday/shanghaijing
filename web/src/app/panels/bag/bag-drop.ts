// 拖放 → 资产命令（P2-C03）：落在同模板的堆叠上是合并，其余是移动（服务端处理交换）。只报意图，不预判结果。
import { ContainerKind } from "../../../gen/shj/v1/asset_types_pb";
import type { AssetCommandSpec } from "../../../state/asset";
import { mergeSpec, moveSpec, type BagItemRef } from "../../../state/asset/bag-commands";
import { containerOf, type AssetState } from "../../../state/asset/view";
import type { DropTarget } from "./bag-ops";

const refOf = (assets: AssetState, id: string): BagItemRef | null => {
  const e = assets.items.get(id) ?? assets.stacks.get(id);
  return e === undefined ? null : { itemId: id, version: e.version };
};

const slotOf = (assets: AssetState, id: string): number | null => containerOf(assets, ContainerKind.BAG)?.slots.find((s) => s.itemId === id)?.slot ?? null;

export function dropSpec(assets: AssetState, fromId: string, target: DropTarget): AssetCommandSpec | null {
  const from = refOf(assets, fromId);
  if (from === null) return null;
  if (target.kind === "slot") return moveSpec(from, ContainerKind.BAG, target.slot);
  if (target.id === fromId) return null;
  const fromStack = assets.stacks.get(fromId);
  const toStack = assets.stacks.get(target.id);
  const into = refOf(assets, target.id);
  if (fromStack !== undefined && toStack !== undefined && into !== null && fromStack.templateId === toStack.templateId) return mergeSpec(from, into);
  const slot = slotOf(assets, target.id);
  return slot === null ? null : moveSpec(from, ContainerKind.BAG, slot);
}
