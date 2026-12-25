// 设置页“操作”分类的快捷键只读列表（P2-C11，总指挥要求）。键位读现有配置：战斗输入（world/input/combat-config.json）、
// 移动键（move-input.ts）、系统窗口（panels/panel-keys.json，占位）；HUD 技能栏与回城按钮显示同一份。
// 这里是缺省键位与行的顺序；改键（UI-SET-002）后的当前键位在 app/keymap，设置页给了键位存储时按它显示。
import combat from "../../../world/input/combat-config.json";
import { MOVE_KEYS } from "../../../world/input/move-input";
import assetWindows from "../../../world/asset-windows.json";
import panelKeys from "../panel-keys.json";

export interface ShortcutRow {
  /** 文案键 loc.ui.settings.hotkeys.action.<id>。 */
  readonly id: string;
  readonly keys: readonly string[];
  /** 世界页还没接上这个键（按了没反应）：列表里标“即将开放”，接线后去掉（总指挥 2026-12-02）。 */
  readonly comingSoon?: boolean;
}

export { keyLabel } from "../../keymap/keymap";

/** 背包、角色窗口在游戏页是否打开（world/asset-windows.json）；关着时快捷键不响应，列表标“即将开放”。 */
export interface PanelFlags {
  readonly bag: boolean;
  readonly character: boolean;
  readonly realm: boolean;
  readonly quest: boolean;
}

export function shortcutRows(flags: PanelFlags): readonly ShortcutRow[] {
  return [
    { id: "move", keys: MOVE_KEYS },
    { id: "attack", keys: combat.attackKeys },
    ...combat.skillKeys.map((key, i) => ({ id: `skill_${i + 1}`, keys: [key] })),
    { id: "recall", keys: combat.recallKeys },
    { id: "map", keys: panelKeys.map },
    { id: "bag", keys: panelKeys.bag, comingSoon: !flags.bag },
    {
      id: "character",
      keys: panelKeys.character,
      comingSoon: !flags.character,
    },
    { id: "realm", keys: panelKeys.realm, comingSoon: !flags.realm },
    { id: "quest", keys: panelKeys.quest, comingSoon: !flags.quest },
    { id: "cycle_target", keys: combat.cycleKeys },
    { id: "interact", keys: combat.interactKeys },
    { id: "cancel_target", keys: combat.cancelKeys },
  ];
}

export const SHORTCUT_ROWS: readonly ShortcutRow[] = shortcutRows(assetWindows);
