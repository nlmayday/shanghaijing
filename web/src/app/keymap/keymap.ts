// 改键（UI-SET-002；总指挥 2026-12-25：先存本地，标“同步未开放”）：可改的动作 → 物理键码（KeyboardEvent.code）。
// 默认值取现有配置（战斗输入 combat-config.json、系统窗口 panel-keys.json），不另写一份。
// 移动（WASD、方向键）、Esc（系统菜单与取消）、Enter（聊天）和物品快捷栏的键是保留键，不能分配给别的动作。
// 改到别的动作在用的键时两者交换，任何动作都不会变成没有键（04_ux/02 UI-SET-002“关键键不可删除”）。
import combat from "../../world/input/combat-config.json";
import { MOVE_KEYS } from "../../world/input/move-input";
import hudConfig from "../panels/hud/hud-config.json";
import panelKeys from "../panels/panel-keys.json";

export const SKILL_ACTIONS = ["skill_1", "skill_2", "skill_3", "skill_4", "skill_5", "skill_6", "skill_7", "skill_8"] as const;
export const PANEL_ACTIONS = ["map", "bag", "character", "realm", "quest"] as const;
export const KEY_ACTIONS = ["attack", ...SKILL_ACTIONS, "recall", "cycle_target", "interact", ...PANEL_ACTIONS] as const;

export type KeyAction = (typeof KEY_ACTIONS)[number];
export type PanelAction = (typeof PANEL_ACTIONS)[number];
export type KeyBindings = Readonly<Record<KeyAction, readonly string[]>>;

const skillKey = (i: number): readonly string[] => [combat.skillKeys[i] ?? ""];
const skillDefaults: Record<(typeof SKILL_ACTIONS)[number], readonly string[]> = {
  skill_1: skillKey(0),
  skill_2: skillKey(1),
  skill_3: skillKey(2),
  skill_4: skillKey(3),
  skill_5: skillKey(4),
  skill_6: skillKey(5),
  skill_7: skillKey(6),
  skill_8: skillKey(7),
};

export const DEFAULT_BINDINGS: KeyBindings = {
  attack: combat.attackKeys,
  ...skillDefaults,
  recall: combat.recallKeys,
  cycle_target: combat.cycleKeys,
  interact: combat.interactKeys,
  map: panelKeys.map,
  bag: panelKeys.bag,
  character: panelKeys.character,
  realm: panelKeys.realm,
  quest: panelKeys.quest,
};

/** 快捷栏格子名（"9"、"Q"）换成键码。 */
const codeOfName = (name: string): string => (/^\d$/u.test(name) ? `Digit${name}` : `Key${name}`);
const HOTBAR_CODES = [...hudConfig.extraKeys.row1, ...hudConfig.extraKeys.row2].map(codeOfName);

const RESERVED: ReadonlySet<string> = new Set([...MOVE_KEYS, ...combat.cancelKeys, "Enter", "NumpadEnter", ...HOTBAR_CODES]);

/** 能分配的键：字母、数字、F1–F12、小键盘数字、空格、Tab 与几个符号键；修饰键、Enter、Esc 等不行。 */
const ASSIGNABLE = /^(?:Key[A-Z]|Digit\d|F(?:[1-9]|1[0-2])|Numpad\d|Space|Tab|Backquote|Minus|Equal|BracketLeft|BracketRight|Semicolon|Quote|Comma|Period|Slash|Backslash)$/u;

export const isReserved = (code: string): boolean => RESERVED.has(code);
const isAssignable = (code: string): boolean => ASSIGNABLE.test(code) && !isReserved(code);

export type RebindResult =
  | { readonly ok: true; readonly bindings: KeyBindings; readonly swapped: KeyAction | null }
  | { readonly ok: false; readonly reason: "reserved" | "invalid" };

/** 把一个动作改成一个键；别的动作在用这个键时两者交换。返回新键位，不改传入的对象。 */
export function rebind(bindings: KeyBindings, action: KeyAction, code: string): RebindResult {
  if (isReserved(code)) return { ok: false, reason: "reserved" };
  if (!ASSIGNABLE.test(code)) return { ok: false, reason: "invalid" };
  if (bindings[action].includes(code)) return { ok: true, bindings, swapped: null };
  const owner = KEY_ACTIONS.find((a) => a !== action && bindings[a].includes(code)) ?? null;
  const previous = bindings[action][0];
  const next: Record<KeyAction, readonly string[]> = { ...bindings, [action]: [code] };
  if (owner !== null) {
    const rest = bindings[owner].filter((k) => k !== code);
    next[owner] = rest.length > 0 ? rest : previous === undefined ? [] : [previous];
  }
  return { ok: true, bindings: next, swapped: owner };
}

/** 存下的键位：只覆盖存了的动作；内容不合法（键码不认识、占保留键、空、两个动作抢同一个键）时整体用默认。 */
export function bindingsFrom(raw: unknown): KeyBindings {
  if (typeof raw !== "object" || raw === null || Array.isArray(raw)) return DEFAULT_BINDINGS;
  const saved = raw as Readonly<Record<string, unknown>>;
  const merged: Record<string, readonly string[]> = { ...DEFAULT_BINDINGS };
  for (const action of KEY_ACTIONS) {
    const v = saved[action];
    if (v === undefined) continue;
    if (!Array.isArray(v) || v.length === 0 || !v.every((k): k is string => typeof k === "string" && isAssignable(k))) return DEFAULT_BINDINGS;
    merged[action] = v;
  }
  const all = KEY_ACTIONS.flatMap((a) => merged[a] ?? []);
  return new Set(all).size === all.length ? (merged as KeyBindings) : DEFAULT_BINDINGS;
}

const ARROWS: Readonly<Record<string, string>> = { ArrowUp: "↑", ArrowDown: "↓", ArrowLeft: "←", ArrowRight: "→" };
const NAMED: Readonly<Record<string, string>> = { Escape: "Esc", Space: "Space", Backquote: "`", Minus: "-", Equal: "=", BracketLeft: "[", BracketRight: "]", Semicolon: ";", Quote: "'", Comma: ",", Period: ".", Slash: "/", Backslash: "\\" };

/** KeyboardEvent.code 换成键帽上的字。 */
export function keyLabel(code: string): string {
  const named = ARROWS[code] ?? NAMED[code];
  if (named !== undefined) return named;
  if (code.startsWith("Key")) return code.slice("Key".length);
  if (code.startsWith("Digit")) return code.slice("Digit".length);
  if (code.startsWith("Numpad")) return `Num${code.slice("Numpad".length)}`;
  return code;
}

/** 动作的键帽文字：取第一个键；没有键时为空串。 */
export function keyLabelOf(bindings: KeyBindings, action: KeyAction): string {
  const code = bindings[action][0];
  return code === undefined ? "" : keyLabel(code);
}
