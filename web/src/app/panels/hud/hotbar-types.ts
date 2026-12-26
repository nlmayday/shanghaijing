// 快捷栏（P2-C17）给 HUD 的展示数据与意图。全是普通数据：由世界侧从资产状态层取出后交给 HUD，
// HUD 自己不引用状态层与协议。数量、冷却都是服务端视图里的值，客户端不算冷却。
import type { ResourceId } from "../../../assets/manifest";
import type { ItemTip } from "../../../ui/ItemHoverTip";
import type { ItemDragPayload } from "../../../ui/item-drag";

export interface HudHotbarCell {
  readonly templateId: string;
  /** 已过文案表的物品名。 */
  readonly name: string;
  readonly iconId?: ResourceId;
  /** 背包里同模板各堆叠数量之和；0 时格子变灰但保留。 */
  readonly count: number;
  /** 冷却中：剩余与总时长（毫秒，来自服务端到期时刻）。 */
  /** 冷却剩余；predicted 为本地预测（用掉以后、服务端冷却回来之前）。 */
  readonly cooldown?: { readonly leftMs: number; readonly totalMs: number; readonly predicted?: true };
  /** 已提交一次使用、服务端结果还没回来：同格不重复发。 */
  readonly pending: boolean;
  /** 背包里该模板第一堆的物品提示（悬停显示）；背包里没有这个物品时不给。 */
  readonly tip?: ItemTip;
}

/** 用不了的原因：服务端拒绝（已是玩家文案），或断网（文案由 HUD 出，世界包不带 HUD 文案表）；n 每次递增。 */
export type HotbarFailure = { readonly key: string; readonly n: number } & ({ readonly text: string } | { readonly kind: "offline" });

export interface HudHotbar {
  /** 键名（1–0、Q–P）→ 该格的物品。 */
  readonly cells: ReadonlyMap<string, HudHotbarCell>;
  readonly failure: HotbarFailure | null;
  /** 把背包里拖来的物品放进某格（只有消耗品，由 HUD 先判断）。 */
  readonly onAssign: (key: string, item: ItemDragPayload) => void;
  readonly onClear: (key: string) => void;
  /** 按键或点击：发一次使用。 */
  readonly onUse: (key: string) => void;
}
