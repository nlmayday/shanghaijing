// 仓库外壳的视图模型（P2 界面骨架，UI-WH-001 角色仓库、UI-WH-002 账号仓库）。容量、来源拆分与物品都由服务端视图给出，
// 客户端不算容量（02_requirements/15 §7）；P2-C01 资产状态层落地后由它填充。存、取、整理只报告意图，不在本地挪物品。
import type { BagCapacity, BagItem } from "../bag/bag-model";

export type WarehouseKind = "character" | "account";

export const WAREHOUSE_SCREEN: Readonly<Record<WarehouseKind, string>> = {
  character: "UI-WH-001",
  account: "UI-WH-002",
};

export interface WarehouseItem extends BagItem {
  /** 角色绑定（只能进原角色仓库，02_requirements/15 §7）；账号绑定与非绑定物品不标。 */
  readonly characterBound?: boolean;
}

/** 仓库或背包一侧的视图：容量形状与背包相同（来源拆分、下一次免费扩容节点）。 */
export interface WarehouseView {
  readonly capacity: BagCapacity;
  readonly items: readonly WarehouseItem[];
}

/** 页面自动关闭的原因（04_ux/02 §3：进入战斗时仓库这类资产页自动关闭；离开 NPC 距离同样关闭）。 */
export type WarehouseClosedReason = "combat" | "distance";

export type StoreBlock = "character_bound";

/** 界面层的存入前置提示：只挡设计里写明、界面能直接看出的情形；最终是否成立由服务端判定。 */
export function storeBlock(kind: WarehouseKind, item: WarehouseItem): StoreBlock | null {
  return kind === "account" && item.characterBound === true ? "character_bound" : null;
}
