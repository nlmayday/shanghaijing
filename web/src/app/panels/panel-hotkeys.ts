// 系统窗口的快捷键（P2-C10/C11 世界接线）：键位读 panel-keys.json，与设置页快捷键列表、HUD 显示同一份。
// 焦点在输入框、文本框、下拉框或可编辑区域里时不生效；按住不放的重复与带 Ctrl/Alt/Meta 的组合键不响应。
import panelKeys from "./panel-keys.json";

export type PanelId = "map" | "bag" | "character" | "realm" | "quest";

const PANEL_KEYS: Readonly<Record<PanelId, readonly string[]>> = { map: panelKeys.map, bag: panelKeys.bag, character: panelKeys.character, realm: panelKeys.realm, quest: panelKeys.quest };

export interface PanelKeyEvent {
  readonly code: string;
  readonly repeat: boolean;
  readonly ctrlKey: boolean;
  readonly altKey: boolean;
  readonly metaKey: boolean;
  readonly target: EventTarget | null;
}

const TYPING_TAGS: ReadonlySet<string> = new Set(["INPUT", "TEXTAREA", "SELECT"]);

/** 焦点在可输入的元素里（输入框、文本框、下拉框、可编辑区域）。 */
export function isTypingTarget(target: EventTarget | null): boolean {
  if (typeof HTMLElement === "undefined" || !(target instanceof HTMLElement)) return false;
  return TYPING_TAGS.has(target.tagName) || target.isContentEditable || target.getAttribute("contenteditable") === "true";
}

/** 这次按键要开关哪个窗口；enabled 是已经接上的窗口，其余的键不响应。 */
/** bindings：当前键位（改键 UI-SET-002，app/keymap 的 KeyBindings 结构相容）；不给用 panel-keys.json 的缺省键。 */
export function panelForKey(e: PanelKeyEvent, enabled: readonly PanelId[], bindings: Readonly<Record<PanelId, readonly string[]>> = PANEL_KEYS): PanelId | null {
  if (e.repeat || e.ctrlKey || e.altKey || e.metaKey || isTypingTarget(e.target)) return null;
  return enabled.find((id) => bindings[id].includes(e.code)) ?? null;
}
