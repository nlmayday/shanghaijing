// 境界节点名（HUD、背包、角色页共用）。文案在主表 loc.realm.node_<两位节点号>.name。
import { hasCopy, lookupCopy } from "./index";

/** 境界节点名；没有文案的节点（0：快照未到或模拟源）留空，不显示键名原文。 */
export function realmNodeLabel(node: number): string {
  const key = `loc.realm.node_${String(node).padStart(2, "0")}.name`;
  return hasCopy(key) ? lookupCopy(key) : "";
}
