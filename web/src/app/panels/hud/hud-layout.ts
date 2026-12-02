// HUD 常驻元素的布局规格（设计单位，PC 基准 1280×720，按窗口等比缩放；P1-C18 PC 优先，手机布局在 P9）。
// 样式里的位置与尺寸取自这份规格，布局测试按同一份数字量面积与中央区域，所以改布局只改这里。
// 左上角色状态、左侧中部任务追踪、上方目标框、右上小地图（PC 更大）、底部居中技能栏；中央 60% 区域留给世界。
export type HudAnchor = "top-left" | "top-center" | "top-right" | "bottom-right" | "bottom-center";

export interface HudRect {
  readonly id: string;
  readonly anchor: HudAnchor;
  /** top-left、top-right 是离所在边的偏移；top-center、bottom-center 的 x 是相对居中位置的水平偏移（0 为居中）；bottom-* 的 y 是离下边的距离；bottom-right 的 x 是离右边的距离。 */
  readonly x: number;
  readonly y: number;
  readonly w: number;
  readonly h: number;
  /** 常驻的可点按钮（必须不小于 44×44）。 */
  readonly interactive: boolean;
  /** 只在特定状态出现（如断线横幅），不算常驻，不计入常态遮挡与中央区域检查。 */
  readonly transient?: boolean;
}

/** PC 技能栏：普攻加 1–8 号，格子边长、间距、普攻与 1 号之间多留的空隙、离下边距离（设计单位）。 */
const BAR = { slot: 52, gap: 6, split: 14, bottom: 16 } as const;
const BAR_KEYS = 9;
const BAR_WIDTH = BAR_KEYS * BAR.slot + (BAR_KEYS - 2) * BAR.gap + BAR.split;

/** 技能栏第 i 格（0 为普攻）中心相对屏幕中线的水平偏移。 */
function barX(i: number): number {
  const left = -BAR_WIDTH / 2 + (i === 0 ? 0 : BAR.slot + BAR.split + (i - 1) * (BAR.slot + BAR.gap));
  return left + BAR.slot / 2;
}

const barSlot = (id: string, i: number): HudRect => ({ id, anchor: "bottom-center", x: barX(i), y: BAR.bottom, w: BAR.slot, h: BAR.slot, interactive: true });

export const HUD_LAYOUT: readonly HudRect[] = [
  { id: "self", anchor: "top-left", x: 16, y: 16, w: 260, h: 84, interactive: false },
  { id: "self-status", anchor: "top-left", x: 16, y: 106, w: 260, h: 26, interactive: false },
  { id: "safe-zone", anchor: "top-left", x: 16, y: 138, w: 150, h: 30, interactive: false },
  { id: "target", anchor: "top-center", x: 0, y: 16, w: 320, h: 76, interactive: false },
  { id: "target-cycle", anchor: "top-center", x: 192, y: 16, w: 44, h: 44, interactive: true },
  { id: "minimap", anchor: "top-right", x: 16, y: 16, w: 200, h: 200, interactive: false },
  { id: "settings", anchor: "top-right", x: 16, y: 224, w: 44, h: 44, interactive: true },
  { id: "net", anchor: "top-right", x: 68, y: 224, w: 56, h: 44, interactive: false },
  // 系统菜单按钮（总指挥 2026-12-02）：右下，拾取列表格的左边（不与它重叠）；Esc 没有可取消的东西时也打开系统菜单。
  { id: "system-menu", anchor: "bottom-right", x: 264, y: 16, w: 44, h: 44, interactive: true },
  // 回城按钮（P2-C10 总指挥裁决）：与设置、网络同一排，在网络左边。
  { id: "recall", anchor: "top-right", x: 132, y: 224, w: 44, h: 44, interactive: true },
  { id: "net-banner", anchor: "top-center", x: 0, y: 104, w: 320, h: 44, interactive: true, transient: true },
  // 任务追踪（P2-C08，04_ux/02 §5.1 左侧中部）：按 3 条布局（条数读 hud-config.json 的 questTrackerVisible），
  // 在中央 60% 区域左边；只在给了追踪数据时出现，但按常驻计入遮挡。
  { id: "quest-tracker", anchor: "top-left", x: 16, y: 196, w: 232, h: 264, interactive: true },
  barSlot("skill-basic", 0),
  ...Array.from({ length: BAR_KEYS - 1 }, (_, i) => barSlot(`skill-${i + 1}`, i + 1)),
  // 回城读条（P2-C10，UI-HUD-007 回城部分）：只在读条、被打断、冷却与重连确认时出现，紧贴技能栏上方，
  // 夹在技能栏与取消区之间，不压任何元素（含临时元素），也不进中央 60% 区域。
  { id: "recall-bar", anchor: "bottom-center", x: 0, y: BAR.bottom + BAR.slot + 4, w: 360, h: 20, interactive: false, transient: true },
  // 拾取列表（P2-C13，UI-HUD-004）：只在靠近掉落时出现，在右下角、技能栏右边、中央 60% 区域之外，
  // 小地图那一排按钮以下；宽度到中央区域右沿为止，表头加 5 条以上（每条不低于 44），多了在格内滚动。
  { id: "loot-list", anchor: "bottom-right", x: 16, y: 16, w: 240, h: 380, interactive: true, transient: true },
  // 取消区：只在拖拽指向期间出现，在技能栏上方。
  { id: "skill-cancel", anchor: "bottom-center", x: 0, y: BAR.bottom + BAR.slot + 24, w: 72, h: 72, interactive: true, transient: true },
];

export interface PlacedRect {
  readonly id: string;
  readonly left: number;
  readonly top: number;
  readonly right: number;
  readonly bottom: number;
  readonly interactive: boolean;
}

export function placeRects(rects: readonly HudRect[], viewW: number, viewH: number): readonly PlacedRect[] {
  return rects.map((r) => {
    const fromRight = r.anchor === "top-right" || r.anchor === "bottom-right";
    const left = r.anchor === "top-left" ? r.x : fromRight ? viewW - r.x - r.w : viewW / 2 - r.w / 2 + r.x;
    const top = r.anchor === "bottom-right" || r.anchor === "bottom-center" ? viewH - r.y - r.h : r.y;
    return { id: r.id, left, top, right: left + r.w, bottom: top + r.h, interactive: r.interactive };
  });
}

export function rectById(id: string): HudRect {
  const rect = HUD_LAYOUT.find((r) => r.id === id);
  if (!rect) throw new Error(`hud layout has no rect ${id}`);
  return rect;
}
