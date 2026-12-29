// HUD 常驻元素的布局规格（固定 CSS 像素：HUD 里 --u 固定为 1px，不随窗口缩放；2026-12-02 用户定画面比例照 mir3 原型，
// 尺寸对照见 docs/architecture/world-projection.md“画面比例基准（mir3 对照）”。P1-C18 PC 优先，手机布局在 P9）。
// 样式里的位置与尺寸取自这份规格，布局测试按同一份数字在 1920×1080 与 1280×720 两种窗口下量，所以改布局只改这里。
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
  /** 常驻的可点按钮（必须不小于 28×28，PC 鼠标点按）。 */
  readonly interactive: boolean;
  /** 格子空处放行指针（点地照常），只有格内标了接指针的部件拦截（状态图标的悬停）。 */
  readonly passThrough?: true;
  /** 只在特定状态出现（如断线横幅），不算常驻，不计入常态遮挡与中央区域检查。 */
  readonly transient?: boolean;
  /** 底框（技能底座、系统按钮面板）：只画底与描边，框住别的格子；计入遮挡，不与框内的格子算重叠。 */
  readonly backdrop?: boolean;
  /** 技能底座一组（bottom-center）：窗口窄到底座会压住聊天框时整体右推 max(0, DOCK_PUSH_K − 窗口宽/2)。 */
  readonly dockPush?: boolean;
  /** 底边锚定的格：高度不超过“窗口高 × 中央区域外的下边带 − y”，窗口矮时收到中央区域下沿为止。 */
  readonly capCenter?: boolean;
}

/** 中央区域占窗口的比例：这块里不放常驻元素（04_ux/02 §5.1）。 */
export const CENTER_FRACTION = 0.6;
/** PC 安全边距（04_ux/02 §2：16 px；总指挥 2026-12-26 定默认布局跟着改）：贴屏幕左、右、上边的块离边这么远。 */
export const HUD_EDGE = 16;
/** 中央区域外的下边带占窗口高的比例。 */
export const EDGE_BAND = (1 - CENTER_FRACTION) / 2;

/** 经验条高度与底部一排（聊天框、技能底座、系统按钮面板）共同的底边：都坐在经验条之上，留同样的间距。 */
const EXP_H = 14;
export const BOTTOM_LINE = EXP_H + 4;

/** 技能格边长、格间距（像素，mir3 对照 46、3）。 */
const CELL = { size: 46, gap: 3 } as const;
const COLS = 10;
const GRID_W = COLS * CELL.size + (COLS - 1) * CELL.gap;
/** 底座下缘内边距、上缘内边距（上缘是中间略高的弧，两端要多留）。 */
const DOCK_PAD = { bottom: 2, top: 6, side: 4 } as const;
const ROW2_Y = BOTTOM_LINE + DOCK_PAD.bottom;
const ROW1_Y = ROW2_Y + CELL.size + CELL.gap;
const ROWS_H = 2 * CELL.size + CELL.gap;
/** 月弧宽度（装得下“当前/上限”一行等宽数字）、普攻格与 1、Q 列之间的间隔、弧与相邻格之间的间隙。 */
const ARC_W = 40;
const BASIC_GAP = 4;
const SIDE_GAP = 2;
/** 网格中线相对屏幕中线的偏移：宽窗口里技能网格正对角色（屏幕中线）。 */
const GRID_SHIFT = 0;

/** 第一排 1–0（1–8 是现有技能位，9、0 未开放），第二排 Q–P（全部未开放）。键名见 hud-config.json。 */
export const ROW1_KEYS = ["1", "2", "3", "4", "5", "6", "7", "8", ...config.extraKeys.row1] as const;
export const ROW2_KEYS = config.extraKeys.row2;

/** 技能格的布局 ID：skill-<键名小写>。1–8 号格与现有技能位 s1–s8 一一对应。 */
export const skillCellId = (key: string): string => `skill-${key.toLowerCase()}`;

/** 第 i 列格子中心相对屏幕中线的水平偏移。 */
const cellX = (i: number): number => GRID_SHIFT - GRID_W / 2 + i * (CELL.size + CELL.gap) + CELL.size / 2;

const cell = (key: string, i: number, y: number): HudRect => ({ id: skillCellId(key), anchor: "bottom-center", x: cellX(i), y, w: CELL.size, h: CELL.size, interactive: true, dockPush: true });

// 从左到右：生命弧（底座最外侧）、普攻格（单独占中间高度）、两排技能格、灵力弧（底座最外侧）。
const BASIC_X = GRID_SHIFT - GRID_W / 2 - BASIC_GAP - CELL.size / 2;
const HP_ARC_X = BASIC_X - CELL.size / 2 - SIDE_GAP - ARC_W / 2;
const MP_ARC_X = GRID_SHIFT + GRID_W / 2 + SIDE_GAP + ARC_W / 2;
const DOCK_LEFT = HP_ARC_X - ARC_W / 2 - DOCK_PAD.side;
const DOCK_RIGHT = MP_ARC_X + ARC_W / 2 + DOCK_PAD.side;
const DOCK_TOP = ROW1_Y + CELL.size + DOCK_PAD.top;
const DOCK_BOTTOM = BOTTOM_LINE;

/** 左下聊天框（mir3 对照 360×160）与它和底座之间的空隙。 */
const CHAT = { x: HUD_EDGE, w: 360, h: 160 } as const;
export const CHAT_DOCK_GAP = 6;
/** 底座右推常数：窗口宽的一半小于它时，底座一组右推差值，保证底座左缘在聊天框右边 CHAT_DOCK_GAP 处。 */
export const DOCK_PUSH_K = CHAT.x + CHAT.w + CHAT_DOCK_GAP - DOCK_LEFT;

const SKILL_RECTS: readonly HudRect[] = [
  { id: "skill-dock", anchor: "bottom-center", x: (DOCK_LEFT + DOCK_RIGHT) / 2, y: DOCK_BOTTOM, w: DOCK_RIGHT - DOCK_LEFT, h: DOCK_TOP - DOCK_BOTTOM, interactive: false, backdrop: true, dockPush: true },
  { id: "hp-arc", anchor: "bottom-center", x: HP_ARC_X, y: ROW2_Y, w: ARC_W, h: ROWS_H, interactive: false, dockPush: true },
  { id: "mp-arc", anchor: "bottom-center", x: MP_ARC_X, y: ROW2_Y, w: ARC_W, h: ROWS_H, interactive: false, dockPush: true },
  { id: "skill-basic", anchor: "bottom-center", x: BASIC_X, y: ROW2_Y + (ROWS_H - CELL.size) / 2, w: CELL.size, h: CELL.size, interactive: true, dockPush: true },
  ...ROW1_KEYS.map((k, i) => cell(k, i, ROW1_Y)),
  ...ROW2_KEYS.map((k, i) => cell(k, i, ROW2_Y)),
];

/** 系统按钮（右下两排各 4 格，设置在最右下）：格宽、格高（mir3 菜单按钮 44×36）、离右边距离、面板内边距。 */
export const SYSTEM_IDS = ["sys-character", "sys-bag", "sys-skills", "sys-quest", "sys-sect", "sys-friends", "sys-shop", "settings"] as const;
const SYS = { w: 44, h: 36, right: HUD_EDGE, pad: 4, cols: 4 } as const;
const SYS_ROWS = Math.ceil(SYSTEM_IDS.length / SYS.cols);
const SYS_PANEL_H = SYS_ROWS * SYS.h + 2 * SYS.pad;
const sysCell = (id: string, i: number): HudRect => {
  const col = i % SYS.cols;
  const row = Math.floor(i / SYS.cols);
  return { id, anchor: "bottom-right", x: SYS.right + (SYS.cols - 1 - col) * SYS.w, y: BOTTOM_LINE + SYS.pad + (SYS_ROWS - 1 - row) * SYS.h, w: SYS.w, h: SYS.h, interactive: true };
};
const SYSTEM_RECTS: readonly HudRect[] = [
  { id: "system-panel", anchor: "bottom-right", x: SYS.right - SYS.pad, y: BOTTOM_LINE, w: SYS.cols * SYS.w + 2 * SYS.pad, h: SYS_PANEL_H, interactive: false, backdrop: true },
  ...SYSTEM_IDS.map(sysCell),
];

/** 小地图：圆框边长、离右边与上边的距离；地图按钮一列在它左边。 */
const MAP = { size: 140, right: HUD_EDGE, top: 30 } as const;
// 切换目标按钮也在这一列（不单独悬在世界画面上，总指挥 2026-12-08）。
export const MAP_BUTTON_IDS = ["map-zoom-in", "map-zoom-out", "map-world", "target-cycle", "recall"] as const;
// 分两组（界面盘点 2026-12-25：5 个圆钮一溜排开挤在一起）：缩放与大地图一组，切换目标与回城一组，组间多留一段。
const MAP_BUTTON = { size: 28, gap: 2, groupGap: 10, inset: 8, firstGroup: 3 } as const;
const mapButtonY = (i: number): number => MAP.top + MAP_BUTTON.inset + i * (MAP_BUTTON.size + MAP_BUTTON.gap) + (i >= MAP_BUTTON.firstGroup ? MAP_BUTTON.groupGap - MAP_BUTTON.gap : 0);
const MAP_RECTS: readonly HudRect[] = [
  { id: "map-name", anchor: "top-right", x: MAP.right + 74, y: 6, w: 96, h: 20, interactive: false },
  { id: "net", anchor: "top-right", x: MAP.right, y: 6, w: 70, h: 20, interactive: false },
  { id: "minimap", anchor: "top-right", x: MAP.right, y: MAP.top, w: MAP.size, h: MAP.size, interactive: false },
  { id: "map-info", anchor: "top-right", x: MAP.right, y: MAP.top + MAP.size + 4, w: MAP.size, h: 20, interactive: false },
  ...MAP_BUTTON_IDS.map(
    (id, i): HudRect => ({ id, anchor: "top-right", x: MAP.right + MAP.size + 6, y: mapButtonY(i), w: MAP_BUTTON.size, h: MAP_BUTTON.size, interactive: true }),
  ),
];

/** 状态图标最大边长（像素，1920 下；tokens.css 的 --hud-buff 上限同值）与行间距；格子按两行定高。 */
export const STATUS_ICON_MAX_PX = 26;
export const STATUS_ROW_GAP_PX = 4;
const STATUS_TOP = HUD_EDGE + 78 + STATUS_ROW_GAP_PX;
/** 目标状态图标最大边长（比自身小一档，tokens.css 的 --hud-buff-target 上限同值）。 */
export const TARGET_STATUS_ICON_MAX_PX = 22;
/** 格子小于 22 像素时（总指挥 2026-12-29）倒计时移到格子下方，占一行小字（--fs-hud-key 10 像素）；两行格的高度按两种情况取大。 */
export const STATUS_TIMER_LINE_PX = 10;
const SMALL_ICON = { self: 20, target: 18 } as const;
const rowsHeight = (big: number, small: number): number =>
  Math.max(2 * big + STATUS_ROW_GAP_PX, 2 * (small + STATUS_TIMER_LINE_PX) + STATUS_ROW_GAP_PX);
const STATUS_H = rowsHeight(STATUS_ICON_MAX_PX, SMALL_ICON.self);
const TARGET_STATUS_H = rowsHeight(TARGET_STATUS_ICON_MAX_PX, SMALL_ICON.target);

export const HUD_LAYOUT: readonly HudRect[] = [
  // 自身框面板（mir3 对照 280×78、头像 64）：框住头像、名字与境界、两条横条（高 14）和下面的增益一排。
  { id: "self", anchor: "top-left", x: HUD_EDGE, y: HUD_EDGE, w: 280, h: 78, interactive: false, backdrop: true },
  // 状态图标（总指挥 2026-12-29，C14）：自身框正下方、与任务追踪同宽，横排排满再换行，固定两行高（没有状态也占着位置）。
  // 格子本身不接指针（空处照常点地），只有图标接悬停（hud-pc.css）。
  { id: "self-status", anchor: "top-left", x: HUD_EDGE, y: STATUS_TOP, w: 220, h: STATUS_H, interactive: false, passThrough: true },
  // 安全区与战斗中标识：自身框面板里条下方那一排的右侧。
  { id: "safe-zone", anchor: "top-left", x: HUD_EDGE + 206, y: HUD_EDGE + 58, w: 70, h: 18, interactive: false },
  // 目标框（mir3 对照宽 340）：自身框的缩小版，紧挨在它右侧；没选中目标时不显示（切换目标按钮在小地图左侧那一列）。
  { id: "target", anchor: "top-left", x: HUD_EDGE + 288, y: HUD_EDGE, w: 340, h: 56, interactive: false },
  // 目标的状态图标（总指挥 2026-12-29）：目标框正下方、同宽，最多两行（超出收成“+N”）；只在有目标时出现。空处放行指针。
  { id: "target-status", anchor: "top-left", x: HUD_EDGE + 288, y: HUD_EDGE + 56 + STATUS_ROW_GAP_PX, w: 340, h: TARGET_STATUS_H, interactive: false, passThrough: true, transient: true },
  // 任务追踪（P2-C08，04_ux/02 §5.1 左侧）：带“任务”标题的面板，宽 220，按 3 条布局（条数读 hud-config.json 的 questTrackerVisible），在中央 60% 区域左边。
  { id: "quest-tracker", anchor: "top-left", x: HUD_EDGE, y: STATUS_TOP + STATUS_H + STATUS_ROW_GAP_PX, w: 220, h: 236, interactive: true },
  ...MAP_RECTS,
  // 聊天框：左下（mir3 对照 360×160），在任务追踪下方、技能底座左边；窗口矮时高度收到中央区域下沿为止。折叠后只剩标签条（格子不变）。
  { id: "chat", anchor: "bottom-left", x: CHAT.x, y: BOTTOM_LINE, w: CHAT.w, h: CHAT.h, interactive: true, capCenter: true },
  // 经验条：贴底横贯全宽的细条，右端百分比。
  { id: "exp", anchor: "bottom-stretch", x: 0, y: 0, w: 0, h: EXP_H, interactive: false },
  ...SKILL_RECTS,
  ...SYSTEM_RECTS,
  // 断线与新版本横幅：在教学提示条（y 80–132）下方，两者同时出现时不重叠（实测 2026-12-25）。
  { id: "net-banner", anchor: "top-center", x: 0, y: 140, w: 320, h: 40, interactive: true, transient: true },
  // 首领条（P2-C15）：附近首领战斗中时出现，上方居中、顶行（自身框与目标框，到 y 66）之下、断线横幅（y 140）之上；
  // 1280 宽时顶行没有空位，所以不与目标框同排。宽 600（总指挥 2026-12-29 前为 640）：两端菱形饰算上后 1920 下不与目标状态格横向交叉；
  // 交叉时（窄窗口且有目标）整体下移，见 bossBarY。
  { id: "boss-bar", anchor: "top-center", x: 0, y: 72, w: 600, h: 64, interactive: false, transient: true },
  // 回城读条（P2-C10，UI-HUD-007 回城部分）：紧贴技能底座上方，不压任何元素（含临时元素），也不进中央 60% 区域。
  { id: "recall-bar", anchor: "bottom-center", x: 0, y: DOCK_TOP + 2, w: 360, h: 20, interactive: false, transient: true, dockPush: true },
  // 拾取提示（总指挥 2026-12-14）：成功拾取“获得 X ×N”，在回城读条上方，三行高；不可点，几秒就淡出。
  { id: "pickup-toasts", anchor: "bottom-center", x: 0, y: DOCK_TOP + 24, w: 320, h: 96, interactive: false, transient: true, dockPush: true },
  // 任务交互按钮（P2-S07f）：拾取提示上方，走到在等交互的点旁才出现。
  { id: "interact", anchor: "bottom-center", x: 0, y: DOCK_TOP + 128, w: 200, h: 36, interactive: true, transient: true, dockPush: true },
  // 拾取列表（P2-C13，UI-HUD-004）：只在靠近掉落时出现，在右下、系统按钮面板上方、中央 60% 区域之外。
  { id: "loot-list", anchor: "bottom-right", x: HUD_EDGE, y: BOTTOM_LINE + SYS_PANEL_H + 8, w: 240, h: 300, interactive: true, transient: true },
  // 取消区：只在拖拽指向期间出现，在回城读条上方。
  { id: "skill-cancel", anchor: "bottom-center", x: 0, y: DOCK_TOP + 26, w: 72, h: 72, interactive: true, transient: true, dockPush: true },
];

export interface PlacedRect {
  readonly id: string;
  readonly left: number;
  readonly top: number;
  readonly right: number;
  readonly bottom: number;
  readonly interactive: boolean;
}

/** 底座一组在窗口宽 viewW 下的右推量。 */
export const dockPushPx = (viewW: number): number => Math.max(0, DOCK_PUSH_K - viewW / 2);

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
      return viewW / 2 - r.w / 2 + r.x + (r.dockPush === true ? dockPushPx(viewW) : 0);
  }
}

export function placeRects(rects: readonly HudRect[], viewW: number, viewH: number): readonly PlacedRect[] {
  return rects.map((r) => {
    const left = leftOf(r, viewW);
    const width = r.anchor === "bottom-stretch" ? viewW - 2 * r.x : r.w;
    const height = r.capCenter === true ? Math.min(r.h, viewH * EDGE_BAND - r.y) : r.h;
    const top = r.anchor.startsWith("bottom") ? viewH - r.y - height : r.y;
    return { id: r.id, left, top, right: left + width, bottom: top + height, interactive: r.interactive };
  });
}

/** HUD 元素之间的标准间距（= tokens 的 --sp-2）。 */
export const HUD_GAP_PX = 8;
/** 首领条两端菱形饰伸出边框的宽度（--sp-4 的一半）。 */
export const BOSS_ORNAMENT_PX = 8;

type RectSource = ReadonlyMap<string, HudRect>;

const rectIn = (rects: RectSource, id: string): HudRect => rects.get(id) ?? rectById(id);

/**
 * 首领条的 y（总指挥 2026-12-29）：有目标、且首领条（含菱形饰）与目标框加状态格横向交叉时，下移到这一块下沿以下留 HUD_GAP_PX；
 * 否则在布局原位。状态格不论有没有图标都算（图标增减时首领条不跳）。
 */
export function bossBarY(viewW: number, rects: RectSource, hasTarget: boolean): number {
  const boss = rectIn(rects, "boss-bar");
  if (!hasTarget) return boss.y;
  const block = placeRects([rectIn(rects, "target"), rectIn(rects, "target-status")], viewW, 0);
  const left = leftOf(boss, viewW) - BOSS_ORNAMENT_PX;
  const right = left + boss.w + 2 * BOSS_ORNAMENT_PX;
  const crosses = block.some((r) => left < r.right && r.left < right);
  return crosses ? Math.max(boss.y, ...block.map((r) => r.bottom + HUD_GAP_PX)) : boss.y;
}

/** 断线横幅的 y：首领条下移时让到首领条下沿加 HUD_GAP_PX。 */
export function netBannerY(bossY: number, rects: RectSource = new Map()): number {
  const boss = rectIn(rects, "boss-bar");
  const net = rectIn(rects, "net-banner");
  return bossY === boss.y ? net.y : Math.max(net.y, bossY + boss.h + HUD_GAP_PX);
}

/** 首领条下移后（默认布局）世界提示要让到的位置：下沿加 HUD_GAP_PX；tokens.css 的 --hud-boss-clear 同值。 */
export const BOSS_LOW_CLEAR_PX = (() => {
  const st = HUD_LAYOUT.find((r) => r.id === "target-status");
  const boss = HUD_LAYOUT.find((r) => r.id === "boss-bar");
  return (st?.y ?? 0) + (st?.h ?? 0) + HUD_GAP_PX + (boss?.h ?? 0) + HUD_GAP_PX;
})();

export function rectById(id: string): HudRect {
  const rect = HUD_LAYOUT.find((r) => r.id === id);
  if (!rect) throw new Error(`hud layout has no rect ${id}`);
  return rect;
}
