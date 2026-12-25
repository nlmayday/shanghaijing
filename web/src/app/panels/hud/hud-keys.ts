// HUD 上显示的键位文字（UI-SET-002 改键后跟着变）：技能栏角标与技能提示（slots）、右下系统按钮角标（system）。
// 缺省取 hud-config.json，样张、测试与没接改键的地方不用改；世界页按当前键位提供上下文。
import { createContext, useContext } from "react";
import { keyLabelOf, type KeyBindings } from "../../keymap/keymap";
import config from "./hud-config.json";

export interface HudKeys {
  /** basic、s1–s8、recall、map。 */
  readonly slots: Readonly<typeof config.keyLabels>;
  /** 系统按钮 ID → 键位文字；空串表示没有快捷键。 */
  readonly system: Readonly<typeof config.systemKeys>;
}

export const DEFAULT_HUD_KEYS: HudKeys = { slots: config.keyLabels, system: config.systemKeys };

export const HudKeysContext = createContext<HudKeys>(DEFAULT_HUD_KEYS);

export const useHudKeys = (): HudKeys => useContext(HudKeysContext);

/** 当前键位 → HUD 文字；还没开放的系统按钮（宗门、好友、商城）照配置。 */
export function hudKeysOf(b: KeyBindings): HudKeys {
  const k = (a: Parameters<typeof keyLabelOf>[1]): string => keyLabelOf(b, a);
  return {
    slots: {
      basic: k("attack"),
      s1: k("skill_1"),
      s2: k("skill_2"),
      s3: k("skill_3"),
      s4: k("skill_4"),
      s5: k("skill_5"),
      s6: k("skill_6"),
      s7: k("skill_7"),
      s8: k("skill_8"),
      recall: k("recall"),
      map: k("map"),
    },
    system: {
      ...config.systemKeys,
      "sys-character": keyLabelOf(b, "character"),
      "sys-bag": keyLabelOf(b, "bag"),
      "sys-skills": keyLabelOf(b, "realm"),
      "sys-quest": keyLabelOf(b, "quest"),
    },
  };
}
