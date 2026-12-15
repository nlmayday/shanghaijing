// 技能栏里物品格的接线（P2-C17）：哪些格可放物品、每格显示什么、按键或点击时做什么。
import type { ReactElement } from "react";
import { th } from "../../../i18n/hud";
import type { ItemDragPayload } from "../../../ui/item-drag";
import config from "./hud-config.json";
import { HotbarCell } from "./HotbarCell";
import type { HudHotbar } from "./hotbar-types";
import { ROW1_KEYS, ROW2_KEYS } from "./hud-layout";
import type { HudSkill } from "./skill-types";

const MS_PER_S = 1000;
const ALL_KEYS: readonly string[] = [...ROW1_KEYS, ...ROW2_KEYS];
const RESERVED: ReadonlySet<string> = new Set(config.hotbarReservedKeys);
/** 第一排 1–8 号键对应的技能位（技能位 s1–s8 与键 1–8 一一对应）。 */
const SKILL_SLOT_OF_KEY: ReadonlyMap<string, HudSkill["slot"]> = new Map((["s1", "s2", "s3", "s4", "s5", "s6", "s7", "s8"] as const).map((s, i) => [String(i + 1), s]));

export interface ReasonState {
  readonly skillId: string;
  readonly text: string;
}

export interface HotbarCells {
  /** 这一格能放物品：快捷栏已接入、键没被别的操作占用、没有已开放的技能。 */
  readonly free: (key: string) => boolean;
  /** 可放格的显示（空格或已放物品）；不可放时为 null。 */
  readonly cellFor: (key: string) => ReactElement | null;
  /** 有物品的格的键，用来绑按键。 */
  readonly pressKeys: ReadonlySet<string>;
  /** 按键或点击某格。 */
  readonly press: (key: string) => void;
}

interface Input {
  readonly hotbar: HudHotbar | undefined;
  readonly skills: readonly HudSkill[];
  readonly reason: ReasonState | null;
  readonly show: (skillId: string, text: string) => void;
}

export const reasonKey = (key: string): string => `hotbar:${key}`;

export function useHotbarCells({ hotbar, skills, reason, show }: Input): HotbarCells {
  const free = (key: string): boolean => {
    if (hotbar === undefined || !ALL_KEYS.includes(key) || RESERVED.has(key)) return false;
    const slot = SKILL_SLOT_OF_KEY.get(key);
    return slot === undefined || !skills.some((s) => s.slot === slot && s.unlocked);
  };
  const press = (key: string): void => {
    const cell = hotbar?.cells.get(key);
    if (hotbar === undefined || cell === undefined) return;
    if (cell.count === 0) show(reasonKey(key), th("loc.ui.hud.hotbar.sold_out"));
    else if (cell.cooldown !== undefined && cell.cooldown.leftMs > 0) show(reasonKey(key), th("loc.ui.hud.skill.cooldown", { seconds: Math.ceil(cell.cooldown.leftMs / MS_PER_S) }));
    else if (!cell.pending) hotbar.onUse(key);
  };
  const onDrop = (key: string, item: ItemDragPayload | null): void => {
    if (item === null || item.category !== "consumable") show(reasonKey(key), th("loc.ui.hud.hotbar.only_consumable"));
    else hotbar?.onAssign(key, item);
  };
  const cellFor = (key: string): ReactElement | null =>
    hotbar === undefined || !free(key) ? null : (
      <HotbarCell
        key={key}
        keyName={key}
        cell={hotbar.cells.get(key) ?? null}
        reason={reason?.skillId === reasonKey(key) ? reason.text : null}
        onDropItem={(item) => onDrop(key, item)}
        onPress={() => press(key)}
        onClear={() => hotbar.onClear(key)}
        onHint={(text) => show(reasonKey(key), text)}
      />
    );
  const pressKeys = new Set(hotbar === undefined ? [] : [...hotbar.cells.keys()].filter(free));
  return { free, cellFor, pressKeys, press };
}

