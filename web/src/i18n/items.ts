// 物品名的取用（背包、角色、仓库按 name_key 显示）：文案表单独成包，随世界分包加载。
import { zhCNItems } from "./locales/zh-CN-items";

const table: Readonly<Record<string, string>> = zhCNItems;

export function hasItemCopy(key: string): boolean {
  return Object.prototype.hasOwnProperty.call(table, key);
}

/** 物品名；表里没有时返回空串（调用方显示兜底名）。 */
export function itemCopy(key: string): string {
  return hasItemCopy(key) ? (table[key] ?? "") : "";
}
