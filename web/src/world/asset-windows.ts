// 游戏页资产窗口的开关（背包、角色、仓库、商店、区域传送）：开关读 asset-windows.json，后端接通对应处理函数后由前端打开。
// 开关关着时一切照旧：系统按钮不给回调（置灰、提示“即将开放”），快捷键不响应，窗口不挂载。
import type { SystemHandlers } from "../app/panels/hud/SystemButtons";
import type { PanelId } from "../app/panels/panel-hotkeys";
import config from "./asset-windows.json";

export type AssetWindowId = "bag" | "character" | "warehouse" | "shop" | "teleport" | "realm" | "quest";
export type AssetWindowFlags = Readonly<Record<AssetWindowId, boolean>>;

export const ASSET_WINDOW_FLAGS: AssetWindowFlags = { bag: config.bag, character: config.character, warehouse: config.warehouse, shop: config.shop, teleport: config.teleport, realm: config.realm, quest: config.quest };

/** 资产接口没接上时：资产窗口一律不开（设置齿轮照常可用）。 */
export const NO_ASSET_WINDOWS: AssetWindowFlags = { bag: false, character: false, warehouse: false, shop: false, teleport: false, realm: false, quest: false };

/** 有快捷键的资产窗口（panel-keys.json）：背包 B、角色 C。仓库与商店没有快捷键。 */
const KEYED_ASSET: readonly (AssetWindowId & PanelId)[] = ["bag", "character", "realm", "quest"];

/** 已接上快捷键的窗口：地图一直有，背包与角色看开关。 */
export function keyedPanels(flags: AssetWindowFlags): readonly PanelId[] {
  return ["map", ...KEYED_ASSET.filter((id) => flags[id])];
}

/**
 * 系统按钮里有入口的资产窗口：角色、背包。仓库没有系统按钮；“商城”按钮是付费外观商城，不是 NPC 商店，
 * NPC 商店只从 NPC 交互打开并带商店 ID（总指挥 2026-12-08），所以商店不在这里。
 */
const SYSTEM_ASSET: readonly (readonly [keyof SystemHandlers, AssetWindowId])[] = [
  ["character", "character"],
  ["bag", "bag"],
  // “技能”按钮（K）打开境界与功法窗口（UI-REALM-001、UI-ART-001）。
  ["skills", "realm"],
  // “任务”按钮（L）打开任务窗口（UI-QUEST-001）。
  ["quest", "quest"],
];

/** 右下系统按钮的回调：只给开关打开的窗口，其余不给（按钮置灰、提示“即将开放”）。 */
export function assetSystemHandlers(flags: AssetWindowFlags, toggle: (id: AssetWindowId) => void): SystemHandlers {
  return Object.fromEntries(SYSTEM_ASSET.filter(([, id]) => flags[id]).map(([button, id]) => [button, () => toggle(id)]));
}

/**
 * 游戏页右下系统按钮的全部回调：资产窗口看开关；设置齿轮一直可用，直接开关设置窗口
 * （总指挥 2026-12-25 选 a）。Esc 在没有窗口打开时仍开系统菜单，由游戏页的 Esc 处理负责。
 */
export function worldSystemHandlers(flags: AssetWindowFlags, toggle: (id: AssetWindowId | "settings") => void): SystemHandlers {
  return { ...assetSystemHandlers(flags, toggle), settings: () => toggle("settings") };
}

export const isAssetWindow = (id: string): id is AssetWindowId => id === "bag" || id === "character" || id === "warehouse" || id === "shop" || id === "teleport" || id === "realm" || id === "quest";
