// 状态图标的线性字形（总指挥 2026-12-29）：按服务端下发的效果类别（EffectState.category）建图标，不按单个技能建。
// 资源 ID 走资源清单（UI_STATUS<类别>_DEFAULT_ICON_V001）：清单里有正式图就用图，没有时画这里的 SVG 字形，
// 美术线出了正式图直接放进清单即可替换，不改代码。字形只用线条，颜色取 currentColor，由 CSS 从 tokens 给（--status-glyph）。
// 没有对应字形的类别（未分类）按有害与否退到通用减益或增益。只被 HUD 分包引用，不进首屏。
import type { ReactElement } from "react";
import { StatusCategory } from "../../../gen/shj/v1/world_combat_pb";
import { rid, type ResourceId } from "../../../assets/manifest";

/** 字形的线条（24×24 画布）。 */
export const STATUS_GLYPHS = {
  // 眩晕等硬控：螺旋。
  hard_cc: <path d="M12 12a1.5 1.5 0 1 1 1.5 1.5 3 3 0 1 1 3-3 4.5 4.5 0 1 1-4.5-4.5 6 6 0 0 1 6 6" />,
  // 定身：钉在地上的桩与根须。
  root: <path d="M12 3v12M12 15c-2 2-4 3-6 6M12 15c2 2 4 3 6 6M4 21h16" />,
  // 击退：墙与离开它的箭头。
  knockback: <path d="M4 4v16M8 12h12M16 8l4 4-4 4" />,
  // 沉默、缴械等行为限制：禁止符号。
  behavior_limit: <path d="M12 3a9 9 0 1 0 0 18 9 9 0 0 0 0-18zM5.6 5.6l12.8 12.8" />,
  // 减速：沙漏。
  slow: <path d="M6 3h12M6 21h12M7 3l5 9-5 9M17 3l-5 9 5 9" />,
  // 禁疗：被划掉的十字。
  anti_heal: <path d="M12 5v14M5 12h14M5 5l14 14" />,
  // 持续伤害：水滴。
  dot: <path d="M12 3c4 5 6 8 6 11a6 6 0 0 1-12 0c0-3 2-6 6-11z" />,
  // 印记（兽印等）：兽爪。
  mark: <path d="M8 17c0-3 2-5 4-5s4 2 4 5c0 2-2 2-4 2s-4 0-4-2zM7 7.5v2M10.5 4.5v2M13.5 4.5v2M17 7.5v2" />,
  // 护盾：盾牌。
  shield: <path d="M12 3l7 3v6c0 4.5-3 7.5-7 9-4-1.5-7-4.5-7-9V6z" />,
  // 霸体：盾牌加十字。
  super_armor: <path d="M12 3l7 3v6c0 4.5-3 7.5-7 9-4-1.5-7-4.5-7-9V6zM12 8v9M8 12h8" />,
  // 属性增益（加速、回复等）：向上箭头。
  buff_stat: <path d="M12 20V5M6 11l6-6 6 6" />,
  // 属性减益：向下箭头。
  stat_debuff: <path d="M12 4v15M6 13l6 6 6-6" />,
  // 门派资源：宝石。
  school_resource: <path d="M12 3l7 9-7 9-7-9zM5 12h14" />,
  // 副本机制：六边形加中心点。
  instance_mechanic: <path d="M12 3l8 4.5v9L12 21l-8-4.5v-9zM12 10.5v3" />,
  // 通用增益与减益：圆里的上下折线。
  buff: <path d="M12 3a9 9 0 1 0 0 18 9 9 0 0 0 0-18zM8 14l4-4 4 4" />,
  debuff: <path d="M12 3a9 9 0 1 0 0 18 9 9 0 0 0 0-18zM8 10l4 4 4-4" />,
} as const;

export type StatusGlyphKey = keyof typeof STATUS_GLYPHS;

const KEY_BY_CATEGORY: Readonly<Partial<Record<StatusCategory, StatusGlyphKey>>> = {
  [StatusCategory.HARD_CC]: "hard_cc",
  [StatusCategory.ROOT]: "root",
  [StatusCategory.KNOCKBACK]: "knockback",
  [StatusCategory.BEHAVIOR_LIMIT]: "behavior_limit",
  [StatusCategory.SLOW]: "slow",
  [StatusCategory.ANTI_HEAL]: "anti_heal",
  [StatusCategory.DOT]: "dot",
  [StatusCategory.MARK]: "mark",
  [StatusCategory.SHIELD]: "shield",
  [StatusCategory.SUPER_ARMOR]: "super_armor",
  [StatusCategory.BUFF_STAT]: "buff_stat",
  [StatusCategory.SCHOOL_RESOURCE]: "school_resource",
  [StatusCategory.INSTANCE_MECHANIC]: "instance_mechanic",
  [StatusCategory.STAT_DEBUFF]: "stat_debuff",
};

/** 类别对应的字形；未分类按有害与否取通用减益或增益。 */
export function statusGlyphKey(category: StatusCategory | undefined, harmful: boolean): StatusGlyphKey {
  return (category === undefined ? undefined : KEY_BY_CATEGORY[category]) ?? (harmful ? "debuff" : "buff");
}

/** 类别图标的资源 ID：`UI_STATUS<字形键去下划线大写>_DEFAULT_ICON_V001`。 */
export function statusIconIdOf(category: StatusCategory | undefined, harmful: boolean): ResourceId {
  return rid(`UI_STATUS${statusGlyphKey(category, harmful).replace(/_/gu, "").toUpperCase()}_DEFAULT_ICON_V001`);
}

export function StatusCategoryGlyph({ glyph }: { readonly glyph: StatusGlyphKey }): ReactElement {
  return (
    <svg className="status-glyph" data-glyph={glyph} viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeLinecap="round" strokeLinejoin="round" aria-hidden="true">
      {STATUS_GLYPHS[glyph]}
    </svg>
  );
}
