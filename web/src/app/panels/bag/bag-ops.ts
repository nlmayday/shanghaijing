// 背包物品操作的界面接口（P2-C03）：外壳只管菜单、对话框和拖放，命令由 Connected 层提交；
// 结果与错误都来自服务端（命令表），这里不预判。
import type { ButtonStateProps, DialogStateProps } from "../../../state/asset";
import { tb } from "../../../i18n/bag";
import type { BagItem } from "./bag-model";

const MS_PER_S = 1000;

export type ItemOp = "equip" | "use" | "lock" | "unlock" | "split" | "discard";
export type MenuAction = ItemOp;

/** 拖放的落点：另一件物品，或空格（按服务端格位号）。 */
export type DropTarget = { readonly kind: "item"; readonly id: string } | { readonly kind: "slot"; readonly slot: number };

export interface BagOps {
  /** 这件物品这个操作现在的状态（等待、断线、错误…），菜单项禁用与对话框都按它。 */
  readonly state: (op: ItemOp, id: string) => DialogStateProps;
  readonly sortState: ButtonStateProps;
  /** 拖放、使用、锁定这类没有对话框的操作被拒时的服务端原因（文案已解出）；没有则为 null。 */
  readonly notice: string | null;
  readonly onMove: (fromId: string, target: DropTarget) => void;
  readonly onUse: (id: string) => void;
  /** 穿上装备：部位取实例的 slot_id，结果等服务端。 */
  readonly onEquip: (id: string) => void;
  readonly onLock: (id: string) => void;
  readonly onUnlock: (id: string) => void;
  /** 拆出 amount 个到第一个空格。 */
  readonly onSplit: (id: string, amount: number) => void;
  /** amount 为 0 表示整件（整堆）。 */
  readonly onDiscard: (id: string, amount: number) => void;
  readonly onSort: () => void;
  /** 收起某个操作的结果（对话框取消、成功后关闭）。 */
  readonly onDismiss: (op: ItemOp, id: string) => void;
  readonly onDismissNotice: () => void;
}

export interface MenuEntry {
  readonly action: MenuAction;
  readonly disabledReason?: string;
}

export interface MenuContext {
  /** 背包没有空格：拆分没有地方放。 */
  readonly full: boolean;
  /** 这个操作被命令状态挡住的原因（断线、同类在查询…）；没有挡住为 null。 */
  readonly blocked: (action: MenuAction) => string | null;
}

/** 菜单里有哪些项：由物品种类决定；禁用原因优先级为待处理、命令被挡住、各项自己的限制。 */
function wanted(item: BagItem): readonly MenuAction[] {
  const list: MenuAction[] = [];
  if (item.category === "equipment") list.push("equip");
  if (item.category === "consumable") list.push("use");
  if (item.count > 1) list.push("split");
  // 实例与堆叠都能锁定（StackView.locked，后端 bffb6be0）。
  list.push(item.locked ? "unlock" : "lock");
  list.push("discard");
  return list;
}

function limit(action: MenuAction, item: BagItem, ctx: MenuContext): string | null {
  if (item.pending === true) return tb("loc.ui.bag.menu.pending");
  const blocked = ctx.blocked(action);
  if (blocked !== null) return blocked;
  if (action === "use" && item.cooldown !== undefined && item.cooldown.leftMs > 0) return tb("loc.ui.bag.menu.use_cooldown", { seconds: Math.ceil(item.cooldown.leftMs / MS_PER_S) });
  if (action === "split" && ctx.full) return tb("loc.ui.bag.menu.split_full");
  if (action === "discard" && item.locked) return tb("loc.ui.bag.menu.discard_locked");
  return null;
}

export function menuEntries(item: BagItem, ctx: MenuContext): readonly MenuEntry[] {
  return wanted(item).map((action) => {
    const disabledReason = limit(action, item, ctx);
    return disabledReason === null ? { action } : { action, disabledReason };
  });
}
