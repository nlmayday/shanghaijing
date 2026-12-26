// 背包物品操作的界面（P2-C03）：右键菜单、拆分数量框、丢弃确认框。命令由 ops 提交，状态与错误来自服务端；这里不预判结果。
import { useEffect, useState, type ReactElement, type ReactNode } from "react";
import { t } from "../../../i18n";
import { tb } from "../../../i18n/bag";
import { Button, ConfirmDialog, ContextMenu, QuantitySelector, type ContextMenuItem } from "../../../ui";
import { ItemTipCard } from "../../../ui/ItemHoverTip";
import { cooldownLeftText } from "../../../ui/cooldown-text";
import type { BagItem, BagView } from "./bag-model";
import { isFull } from "./bag-model";
import { menuEntries, type BagOps, type DropTarget, type ItemOp, type MenuAction } from "./bag-ops";

type Overlay = { readonly kind: "menu"; readonly id: string; readonly x: number; readonly y: number } | { readonly kind: "split"; readonly id: string } | { readonly kind: "discard"; readonly id: string } | { readonly kind: "detail"; readonly id: string } | null;

/** 菜单里“查看详情”的 ID（不是资产操作，不走 ops）。 */
const DETAIL = "detail";

const MENU_LABEL: Record<MenuAction, "loc.ui.bag.menu.equip" | "loc.ui.bag.menu.use" | "loc.ui.bag.menu.split" | "loc.ui.bag.menu.lock" | "loc.ui.bag.menu.unlock" | "loc.ui.bag.menu.discard"> = {
  equip: "loc.ui.bag.menu.equip",
  use: "loc.ui.bag.menu.use",
  split: "loc.ui.bag.menu.split",
  lock: "loc.ui.bag.menu.lock",
  unlock: "loc.ui.bag.menu.unlock",
  discard: "loc.ui.bag.menu.discard",
};

/** 对话框关闭时收起这个操作的结果；成功后自动关闭。 */
function useAutoClose(ops: BagOps, op: ItemOp, id: string, close: () => void): boolean {
  const success = ops.state(op, id).state === "success";
  useEffect(() => {
    if (!success) return;
    ops.onDismiss(op, id);
    close();
  }, [success]); // eslint-disable-line react-hooks/exhaustive-deps
  return success;
}

interface DialogProps {
  readonly ops: BagOps;
  readonly item: BagItem;
  readonly close: () => void;
}

function SplitDialog({ ops, item, close }: DialogProps): ReactElement | null {
  const [amount, setAmount] = useState(1);
  const done = useAutoClose(ops, "split", item.instanceId, close);
  if (done) return null;
  const state = ops.state("split", item.instanceId);
  const cancel = (): void => {
    ops.onDismiss("split", item.instanceId);
    close();
  };
  return (
    <ConfirmDialog
      {...(state.state === "success" ? { state: "idle" as const } : state)}
      title={tb("loc.ui.bag.split.title", { name: item.name })}
      confirmLabel={tb("loc.ui.bag.split.confirm")}
      onConfirm={() => ops.onSplit(item.instanceId, amount)}
      onCancel={cancel}
    >
      <p>{tb("loc.ui.bag.split.hint")}</p>
      <QuantitySelector view="ready" label={tb("loc.ui.bag.split.quantity")} value={amount} min={1} max={item.count - 1} maxReason={tb("loc.ui.bag.split.max_reason")} onChange={setAmount} />
    </ConfirmDialog>
  );
}

function DiscardDialog({ ops, item, close }: DialogProps): ReactElement | null {
  const [amount, setAmount] = useState(item.count);
  const done = useAutoClose(ops, "discard", item.instanceId, close);
  if (done) return null;
  const state = ops.state("discard", item.instanceId);
  const cancel = (): void => {
    ops.onDismiss("discard", item.instanceId);
    close();
  };
  const object = item.quality === null ? tb("loc.ui.bag.discard.object_unknown_quality", { name: item.name }) : tb("loc.ui.bag.discard.object", { name: item.name, quality: t(`loc.ui.quality.${item.quality}`) });
  return (
    <ConfirmDialog
      {...(state.state === "success" ? { state: "idle" as const } : state)}
      danger
      title={tb("loc.ui.bag.discard.title")}
      facts={{ object, quantity: tb("loc.ui.bag.discard.fact_quantity", { count: amount }), result: tb("loc.ui.bag.discard.result") }}
      confirmLabel={tb("loc.ui.bag.discard.confirm")}
      // 数量等于整堆时报 0（服务端：0 表示整件）。
      onConfirm={() => ops.onDiscard(item.instanceId, amount === item.count ? 0 : amount)}
      onCancel={cancel}
    >
      <p>{tb("loc.ui.bag.discard.body")}</p>
      {item.count > 1 ? <QuantitySelector view="ready" label={tb("loc.ui.bag.discard.quantity")} value={amount} min={1} max={item.count} maxReason={tb("loc.ui.bag.discard.max_reason")} onChange={setAmount} /> : null}
    </ConfirmDialog>
  );
}

export interface SlotActions {
  readonly slotId: string;
  readonly onMoveItem: (from: string, to: string) => void;
  readonly onContextMenu?: (at: { readonly x: number; readonly y: number }) => void;
  readonly onDoubleClick?: () => void;
}

const ITEM_PREFIX = "i:";
const SLOT_PREFIX = "s:";

export const blankSlotId = (slot: number): string => `${SLOT_PREFIX}${slot}`;

function parseTarget(id: string): DropTarget | null {
  if (id.startsWith(ITEM_PREFIX)) return { kind: "item", id: id.slice(ITEM_PREFIX.length) };
  if (id.startsWith(SLOT_PREFIX)) return { kind: "slot", slot: Number(id.slice(SLOT_PREFIX.length)) };
  return null;
}

export interface BagActions {
  readonly overlay: ReactNode;
  /** 有物品的格的操作；没有 ops 时为空（不可拖、没有菜单）。 */
  readonly forItem: (item: BagItem) => Partial<SlotActions>;
  /** 空格作为拖放落点。 */
  readonly forBlank: (slot: number) => Partial<SlotActions>;
  /** 本地提示（冷却中双击）；关掉或再次操作前一直显示。 */
  readonly hint: string | null;
  readonly clearHint: () => void;
}

export function useBagActions(bag: BagView, ops: BagOps | undefined, onInspect?: (instanceId: string) => void): BagActions {
  const [overlay, setOverlay] = useState<Overlay>(null);
  const [hint, setHint] = useState<string | null>(null);
  const clearHint = (): void => setHint(null);
  if (ops === undefined) return { overlay: null, forItem: () => ({}), forBlank: () => ({}), hint: null, clearHint };
  const close = (): void => setOverlay(null);
  const find = (id: string): BagItem | undefined => bag.items.find((i) => i.instanceId === id);
  const onMoveItem = (from: string, to: string): void => {
    const target = parseTarget(to);
    if (from.startsWith(ITEM_PREFIX) && target !== null) ops.onMove(from.slice(ITEM_PREFIX.length), target);
  };
  const consumeOrHint = (item: BagItem): void => {
    if (item.cooldown !== undefined && item.cooldown.leftMs > 0) setHint(cooldownLeftText(item.cooldown.leftMs));
    else {
      setHint(null);
      ops.onUse(item.instanceId);
    }
  };
  const forItem = (item: BagItem): Partial<SlotActions> => {
    const onContextMenu: SlotActions["onContextMenu"] = (at) => setOverlay({ kind: "menu", id: item.instanceId, x: at.x, y: at.y });
    // 待处理：只能看菜单（全部禁用并说明），不能拖、不能双击使用。
    if (item.pending === true) return { onContextMenu };
    return {
      slotId: `${ITEM_PREFIX}${item.instanceId}`,
      onMoveItem,
      onContextMenu,
      // 冷却中双击不发，提示还剩多久（菜单里的“使用”同样禁用并写剩余秒数）。
      ...(item.category === "consumable" ? { onDoubleClick: () => consumeOrHint(item) } : {}),
      // 装备双击即穿上（结果等服务端，不在本地挪格）。
      ...(item.category === "equipment" ? { onDoubleClick: () => ops.onEquip(item.instanceId) } : {}),
    };
  };
  const forBlank = (slot: number): Partial<SlotActions> => ({ slotId: blankSlotId(slot), onMoveItem });
  const openDetail = (item: BagItem): void => {
    setOverlay({ kind: "detail", id: item.instanceId });
    // asset.instance.inspected 只对实例（装备、兽魂）发，堆叠物品不发（06_data/03）。
    if (item.category === "equipment" || item.category === "soul") onInspect?.(item.instanceId);
  };
  return { overlay: overlayNode(overlay, bag, ops, find, setOverlay, close, openDetail), forItem, forBlank, hint, clearHint };
}

function overlayNode(overlay: Overlay, bag: BagView, ops: BagOps, find: (id: string) => BagItem | undefined, setOverlay: (o: Overlay) => void, close: () => void, openDetail: (item: BagItem) => void): ReactNode {
  if (overlay === null) return null;
  const item = find(overlay.id);
  if (item === undefined) return null;
  if (overlay.kind === "split") return <SplitDialog key={overlay.id} ops={ops} item={item} close={close} />;
  if (overlay.kind === "discard") return <DiscardDialog key={overlay.id} ops={ops} item={item} close={close} />;
  if (overlay.kind === "detail") return item.tip === undefined ? null : <DetailCard key={overlay.id} item={item} tip={item.tip} close={close} />;
  const blocked = (a: MenuAction): string | null => {
    const s = ops.state(a, item.instanceId);
    return s.state === "disabled" ? s.disabledReason : null;
  };
  const entries = menuEntries(item, { full: isFull(bag.capacity), blocked });
  const detail: ContextMenuItem[] = item.tip === undefined ? [] : [{ id: DETAIL, label: tb("loc.ui.bag.menu.detail") }];
  const items: ContextMenuItem[] = [...detail, ...entries.map((e) => ({ id: e.action, label: tb(MENU_LABEL[e.action]), ...(e.disabledReason === undefined ? {} : { disabledReason: e.disabledReason }), ...(e.action === "discard" ? { danger: true } : {}) }))];
  const select = (id: string): void => {
    if (id === DETAIL) return openDetail(item);
    const action = id as MenuAction;
    if (action === "equip" || action === "use" || action === "lock" || action === "unlock") {
      close();
      if (action === "equip") ops.onEquip(item.instanceId);
      else if (action === "use") ops.onUse(item.instanceId);
      else if (action === "lock") ops.onLock(item.instanceId);
      else ops.onUnlock(item.instanceId);
      return;
    }
    setOverlay({ kind: action, id: item.instanceId });
  };
  return <ContextMenu label={tb("loc.ui.bag.menu.title")} x={overlay.x} y={overlay.y} items={items} onSelect={select} onClose={close} />;
}

/** 钉住的物品详情卡（P2-C03）：与悬停提示同一份内容，关掉才消失；停在背包窗口里，不挡世界操作。 */
function DetailCard({ item, tip, close }: { readonly item: BagItem; readonly tip: NonNullable<BagItem["tip"]>; readonly close: () => void }): ReactElement {
  return (
    <div className="bag__detail" role="dialog" aria-label={tb("loc.ui.bag.detail.title", { name: item.name })} data-testid="bag-detail">
      <ItemTipCard tip={tip} />
      <Button label={tb("loc.ui.bag.detail.close")} state="idle" variant="secondary" hideNote onPress={close} />
    </div>
  );
}
