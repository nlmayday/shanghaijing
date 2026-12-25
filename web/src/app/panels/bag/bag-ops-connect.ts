// 背包物品操作接资产会话（P2-C03）：把界面意图变成资产命令，状态与错误取自命令表（服务端结果）。
// 客户端不预判：交换、超出单格上限、解锁冷却、锁定物不能丢弃等全由服务端判定，这里只显示服务端错误码对应的文案。
import { useEffect } from "react";
import { AssetViewKind } from "../../../gen/shj/v1/asset_pb";
import { ContainerKind } from "../../../gen/shj/v1/asset_types_pb";
import { ErrorCode } from "../../../gen/shj/v1/errors_pb";
import { lookupCopy } from "../../../i18n";
import { assetErrorCopyKey } from "../../../i18n/errors";
import { buttonStateOf, commandControl, dialogStateOf, useAssetSnapshot, type AssetCommandSpec, type AssetSession, type DialogStateProps } from "../../../state/asset";
import { equipSpec } from "../../../state/asset/inventory-commands";
import { discardSpec, lockSpec, splitSpec, unlockSpec, useSpec as consumeSpec, type BagItemRef } from "../../../state/asset/bag-commands";
import { sortSpec } from "../../../state/asset/inventory-commands";
import type { AssetSnapshot, CommandEntry } from "../../../state/asset/table";
import { containerOf, type AssetState } from "../../../state/asset/view";
import { dropSpec } from "./bag-drop";
import type { BagOps, ItemOp } from "./bag-ops";

/** 背包里第一个没有物品的格位号；没有空格为 null（容量取服务端给的值）。 */
export function firstEmptySlot(assets: AssetState): number | null {
  const bag = containerOf(assets, ContainerKind.BAG);
  if (bag === null) return null;
  const used = new Set(bag.slots.map((s) => s.slot));
  for (let slot = 0; slot < bag.capacity; slot += 1) if (!used.has(slot)) return slot;
  return null;
}

const refOf = (assets: AssetState, id: string): BagItemRef | null => {
  const e = assets.items.get(id) ?? assets.stacks.get(id);
  return e === undefined ? null : { itemId: id, version: e.version };
};

/** 没有对话框的操作（拖放、使用、锁定、解锁）：被拒时进提示条；拆分与丢弃的原因留在各自的确认框里。 */
const NOTICE_KEY = /^(move|merge|use|equip|lock|unlock):/u;
const isFailure = (e: CommandEntry): boolean => e.phase === "rejected" || e.phase === "failed" || e.phase === "retryable";
const failuresOf = (s: AssetSnapshot): CommandEntry[] => [...s.commands.values()].filter((e) => NOTICE_KEY.test(e.key) && isFailure(e));

/** 只用来取按钮键、操作与对象（判断状态），不会提交，版本占位。 */
function probeSpec(op: ItemOp, id: string): AssetCommandSpec {
  const ref: BagItemRef = { itemId: id, version: 0n };
  switch (op) {
    case "equip":
      return equipSpec(id, "", 0n);
    case "use":
      return consumeSpec(ref, 0n);
    case "lock":
      return lockSpec(ref);
    case "unlock":
      return unlockSpec(ref);
    case "split":
      return splitSpec(ref, 0n, ContainerKind.BAG, 0);
    case "discard":
      return discardSpec(ref, 0n);
  }
}

/** 版本冲突：对每条冲突只重新取一次容器视图，视图到达前旧视图保留。 */
function useStaleRefresh(session: AssetSession, stale: readonly CommandEntry[]): void {
  const ids = stale.map((e) => e.requestId).join("|");
  useEffect(() => {
    if (ids !== "") session.requestView([AssetViewKind.CONTAINERS]);
  }, [ids, session]);
}

export function useBagOps(session: AssetSession): BagOps {
  const snapshot = useAssetSnapshot(session);
  const { assets } = snapshot;
  const failures = failuresOf(snapshot);
  useStaleRefresh(session, failures.filter((e) => e.errorCode === ErrorCode.ASSET_STALE_VERSION));

  const send = (make: (r: BagItemRef) => AssetCommandSpec, id: string): void => {
    const ref = refOf(session.get().assets, id);
    if (ref === null) return;
    failuresOf(session.get()).forEach((e) => session.dismiss(e.key));
    void session.submit(make(ref));
  };
  const bag = containerOf(assets, ContainerKind.BAG);
  const sort = sortSpec(ContainerKind.BAG, bag?.containerId ?? "", bag?.version ?? 0n);
  const first = failures[0];

  return {
    state: (op, id): DialogStateProps => dialogStateOf(commandControl(snapshot, probeSpec(op, id))),
    sortState: buttonStateOf(commandControl(snapshot, sort)),
    notice: first === undefined ? null : lookupCopy(assetErrorCopyKey(first.errorCode, first.operation)),
    onMove: (fromId, target) => {
      const spec = dropSpec(session.get().assets, fromId, target);
      if (spec === null) return;
      failuresOf(session.get()).forEach((e) => session.dismiss(e.key));
      void session.submit(spec);
    },
    onUse: (id) => send((r) => consumeSpec(r, 0n), id),
    onEquip: (id) => {
      // 部位取实例的 slot_id；没有时留空，由服务端放进该装备的部位（B07 合同）。
      const slot = session.get().assets.items.get(id)?.slotId ?? "";
      send((r) => equipSpec(r.itemId, slot, r.version), id);
    },
    onLock: (id) => send(lockSpec, id),
    onUnlock: (id) => send(unlockSpec, id),
    onSplit: (id, amount) => {
      const slot = firstEmptySlot(session.get().assets);
      if (slot === null) return;
      send((r) => splitSpec(r, BigInt(amount), ContainerKind.BAG, slot), id);
    },
    onDiscard: (id, amount) => send((r) => discardSpec(r, BigInt(amount)), id),
    onSort: () => void session.submit(sort),
    onDismiss: (op, id) => session.dismiss(probeSpec(op, id).key),
    onDismissNotice: () => failuresOf(session.get()).forEach((e) => session.dismiss(e.key)),
  };
}
