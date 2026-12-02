// HUD 常驻元素的布局规格（设计单位，PC 基准 1280×720，按窗口等比缩放；P1-C18 PC 优先，手机布局在 P9）。
// 样式里的位置与尺寸取自这份规格，布局测试按同一份数字量面积与中央区域，所以改布局只改这里。
// DEC-2026-167 PC 布局（用户选定方案 C）：左上自身框与紧挨的目标框，左侧任务追踪，左下聊天框；
// 右上圆形小地图（上方地图名、右上延迟、下沿坐标，左侧一列地图按钮）；底部居中双排 20 格技能栏，
// 两侧月弧资源槽，连同普攻键坐在技能底座里；右下系统按钮面板；贴底横贯的经验条。中央 60% 区域留给世界。
import config from "./hud-config.json";

export type HudAnchor = "top-left" | "top-center" | "top-right" | "bottom-left" | "bottom-right" | "bottom-center" | "bottom-stretch";

export interface HudRect {
  readonly id: string;
  readonly anchor: HudAnchor;
  /**
   * top-left、top-right、bottom-left、bottom-right 是离所在边的偏移；top-center、bottom-center 的 x 是相对居中位置的水平偏移（0 为居中）；
   * bottom-* 的 y 是离下边的距离；bottom-stretch 左右各留 x、横贯全宽（w 不用）。
   */
  readonly x: number;
  readonly y: number;
  readonly w: number;
  readonly h: number;
  /** 常驻的可点按钮（必须不小于 44×44）。 */
  readonly interactive: boolean;
  /** 只在特定状态出现（如断线横幅），不算常驻，不计入常态遮挡与中央区域检查。 */
  readonly transient?: boolean;
  /** 底框（技能底座、系统按钮面板）：只画底与描边，框住别的格子；计入遮挡，不与框内的格子算重叠。 */
  readonly backdrop?: boolean;
}

/** 经验条高度与底部一排（聊天框、技能底座、系统按钮面板）共同的底边：都坐在经验条之上，留同样的间距。 */
const EXP_H = 18;
export const BOTTOM_LINE = EXP_H + 4;

/** 技能格边长、格间距（设计单位）。 */
const CELL = { size: 44, gap: 2 } as const;
const COLS = 10;
const GRID_W = COLS * CELL.size + (COLS - 1) * CELL.gap;
/** 底座下缘内边距、上缘内边距（上缘是中间略高的弧，两端要多留）。 */
const DOCK_PAD = { bottom: 2, top: 8, side: 4 } as const;
const ROW2_Y = BOTTOM_LINE + DOCK_PAD.bottom;
const ROW1_Y = ROW2_Y + CELL.size + CELL.gap;
const ROWS_H = 2 * CELL.size + CELL.gap;
/** 月弧宽度（装得下“当前/上限”一行等宽数字）、普攻格与 1、Q 列之间的间隔、弧与相邻格之间的间隙。 */
const ARC_W = 42;
const BASIC_GAP = 4;
const SIDE_GAP = 2;
/**
 * 网格中线相对屏幕中线的偏移：普攻格与左弧让左侧比右侧宽，底座整体夹在聊天框与系统按钮面板之间，
 * 网格略向左（方案 C 概念图里底座同样偏左）。
 */
const GRID_SHIFT = -9;

/** 第一排 1–0（1–8 是现有技能位，9、0 未开放），第二排 Q–P（全部未开放）。键名见 hud-config.json。 */
export const ROW1_KEYS = ["1", "2", "3", "4", "5", "6", "7", "8", ...config.extraKeys.row1] as const;
export const ROW2_KEYS = config.extraKeys.row2;

/** 技能格的布局 ID：skill-<键名小写>。1–8 号格与现有技能位 s1–s8 一一对应。 */
export const skillCellId = (key: string): string => `skill-${key.toLowerCase()}`;

/** 第 i 列格子中心相对屏幕中线的水平偏移。 */
const cellX = (i: number): number => GRID_SHIFT - GRID_W / 2 + i * (CELL.size + CELL.gap) + CELL.size / 2;

const cell = (key: string, i: number, y: number): HudRect => ({ id: skillCellId(key), anchor: "bottom-center", x: cellX(i), y, w: CELL.size, h: CELL.size, interactive: true });

// 从左到右：生命弧（底座最外侧）、普攻格（单独占中间高度）、两排技能格、灵力弧（底座最外侧）。
const BASIC_X = GRID_SHIFT - GRID_W / 2 - BASIC_GAP - CELL.size / 2;
const HP_ARC_X = BASIC_X - CELL.size / 2 - SIDE_GAP - ARC_W / 2;
const MP_ARC_X = GRID_SHIFT + GRID_W / 2 + SIDE_GAP + ARC_W / 2;
const DOCK_LEFT = HP_ARC_X - ARC_W / 2 - DOCK_PAD.side;
const DOCK_RIGHT = MP_ARC_X + ARC_W / 2 + DOCK_PAD.side;
const DOCK_TOP = ROW1_Y + CELL.size + DOCK_PAD.top;
const DOCK_BOTTOM = BOTTOM_LINE;

const SKILL_RECTS: readonly HudRect[] = [
  { id: "skill-dock", anchor: "bottom-center", x: (DOCK_LEFT + DOCK_RIGHT) / 2, y: DOCK_BOTTOM, w: DOCK_RIGHT - DOCK_LEFT, h: DOCK_TOP - DOCK_BOTTOM, interactive: false, backdrop: true },
  { id: "hp-arc", anchor: "bottom-center", x: HP_ARC_X, y: ROW2_Y, w: ARC_W, h: ROWS_H, interactive: false },
  { id: "mp-arc", anchor: "bottom-center", x: MP_ARC_X, y: ROW2_Y, w: ARC_W, h: ROWS_H, interactive: false },
  { id: "skill-basic", anchor: "bottom-center", x: BASIC_X, y: ROW2_Y + (ROWS_H - CELL.size) / 2, w: CELL.size, h: CELL.size, interactive: true },
  ...ROW1_KEYS.map((k, i) => cell(k, i, ROW1_Y)),
  ...ROW2_KEYS.map((k, i) => cell(k, i, ROW2_Y)),
];

/** 系统按钮（右下一排 8 格，设置在最右）：格宽、格高、离下边距离。 */
export const SYSTEM_IDS = ["sys-character", "sys-bag", "sys-skills", "sys-quest", "sys-sect", "sys-friends", "sys-shop", "settings"] as const;
const SYS = { w: 44, h: 44, right: 12, pad: 4 } as const;
const SYSTEM_RECTS: readonly HudRect[] = [
  {
    id: "system-panel",
    anchor: "bottom-right",
    x: SYS.right - SYS.pad,
    y: BOTTOM_LINE,
    w: SYSTEM_IDS.length * SYS.w + 2 * SYS.pad,
    h: SYS.h + 2 * SYS.pad,
    interactive: false,
    backdrop: true,
  },
  ...SYSTEM_IDS.map((id, i): HudRect => ({ id, anchor: "bottom-right", x: SYS.right + (SYSTEM_IDS.length - 1 - i) * SYS.w, y: BOTTOM_LINE + SYS.pad, w: SYS.w, h: SYS.h, interactive: true })),
];

/** 小地图：圆框边长、离右边与上边的距离；地图按钮一列在它左边。 */
const MAP = { size: 180, right: 12, top: 32 } as const;
export const MAP_BUTTON_IDS = ["map-zoom-in", "map-zoom-out", "map-world", "recall"] as const;
const MAP_BUTTON = { size: 44, gap: 4, inset: 8 } as const;
const MAP_RECTS: readonly HudRect[] = [
  { id: "map-name", anchor: "top-right", x: MAP.right + 84, y: 6, w: 96, h: 22, interactive: false },
  { id: "net", anchor: "top-right", x: MAP.right, y: 6, w: 80, h: 22, interactive: false },
  { id: "minimap", anchor: "top-right", x: MAP.right, y: MAP.top, w: MAP.size, h: MAP.size, interactive: false },
  { id: "map-info", anchor: "top-right", x: MAP.right, y: MAP.top + MAP.size + 4, w: MAP.size, h: 22, interactive: false },
  ...MAP_BUTTON_IDS.map(
    (id, i): HudRect => ({ id, anchor: "top-right", x: MAP.right + MAP.size + 6, y: MAP.top + MAP_BUTTON.inset + i * (MAP_BUTTON.size + MAP_BUTTON.gap), w: MAP_BUTTON.size, h: MAP_BUTTON.size, interactive: true }),
  ),
];

export const HUD_LAYOUT: readonly HudRect[] = [
  // 自身框：大圆头像（门派色圈）、等级角标、名字、生命与灵力横条，下一行增益图标。
  // 自身框面板（方案 C 第三轮：以 1920 宽量头像直径约 150 像素＝100 单位）：框住头像、名字与境界、两条横条和下面的增益一排。
  { id: "self", anchor: "top-left", x: 12, y: 8, w: 338, h: 110, interactive: false, backdrop: true },
  // 增益图标一排：固定高度，没有增益也占着位置；安全区标识在同一排右侧（都在自身框面板里）。
  { id: "self-status", anchor: "top-left", x: 124, y: 88, w: 140, h: 24, interactive: false },
  { id: "safe-zone", anchor: "top-left", x: 268, y: 88, w: 76, h: 24, interactive: false },
  // 目标框：自身框的缩小版，紧挨在它右侧；没选中目标时不显示，切换目标按钮仍在旁边。
  { id: "target", anchor: "top-left", x: 358, y: 8, w: 250, h: 64, interactive: false },
  { id: "target-cycle", anchor: "top-left", x: 616, y: 8, w: 44, h: 44, interactive: true },
  // 任务追踪（P2-C08，04_ux/02 §5.1 左侧中部）：带“任务”标题的面板，按 3 条布局（条数读 hud-config.json 的 questTrackerVisible），在中央 60% 区域左边。
  { id: "quest-tracker", anchor: "top-left", x: 12, y: 126, w: 232, h: 264, interactive: true },
  ...MAP_RECTS,
  // 聊天框：左下，在任务追踪下方、技能底座左边；折叠后只剩标签条（格子不变）。
  // 方案 C 第三轮：约 440×200 像素（1920 宽）；宽过中央区域左沿，所以高度到中央区域下沿为止（290×122 单位，约 435×183 像素）。
  { id: "chat", anchor: "bottom-left", x: 12, y: BOTTOM_LINE, w: 290, h: 122, interactive: true },
  // 经验条：贴底横贯全宽，右端百分比。
  { id: "exp", anchor: "bottom-stretch", x: 0, y: 0, w: 0, h: EXP_H, interactive: false },
  ...SKILL_RECTS,
  ...SYSTEM_RECTS,
  { id: "net-banner", anchor: "top-center", x: 0, y: 104, w: 320, h: 44, interactive: true, transient: true },
  // 回城读条（P2-C10，UI-HUD-007 回城部分）：紧贴技能底座上方，不压任何元素（含临时元素），也不进中央 60% 区域。
  { id: "recall-bar", anchor: "bottom-center", x: 0, y: DOCK_TOP + 2, w: 360, h: 20, interactive: false, transient: true },
  // 拾取列表（P2-C13，UI-HUD-004）：只在靠近掉落时出现，在右下、系统按钮面板上方、中央 60% 区域之外。
  { id: "loot-list", anchor: "bottom-right", x: 12, y: BOTTOM_LINE + SYS.h + 2 * SYS.pad + 8, w: 240, h: 300, interactive: true, transient: true },
  // 取消区：只在拖拽指向期间出现，在回城读条上方。
  { id: "skill-cancel", anchor: "bottom-center", x: 0, y: DOCK_TOP + 26, w: 72, h: 72, interactive: true, transient: true },
];

export interface PlacedRect {
  readonly id: string;
  readonly left: number;
  readonly top: number;
  readonly right: number;
  readonly bottom: number;
  readonly interactive: boolean;
}

function leftOf(r: HudRect, viewW: number): number {
  switch (r.anchor) {
    case "top-left":
    case "bottom-left":
    case "bottom-stretch":
      return r.x;
    case "top-right":
    case "bottom-right":
      return viewW - r.x - r.w;
    default:
      return viewW / 2 - r.w / 2 + r.x;
  }
}

export function placeRects(rects: readonly HudRect[], viewW: number, viewH: number): readonly PlacedRect[] {
  return rects.map((r) => {
    const left = leftOf(r, viewW);
    const width = r.anchor === "bottom-stretch" ? viewW - 2 * r.x : r.w;
    const top = r.anchor.startsWith("bottom") ? viewH - r.y - r.h : r.y;
    return { id: r.id, left, top, right: left + width, bottom: top + r.h, interactive: r.interactive };
  });
}

export function rectById(id: string): HudRect {
  const rect = HUD_LAYOUT.find((r) => r.id === id);
  if (!rect) throw new Error(`hud layout has no rect ${id}`);
  return rect;
}
