// HUD 常驻元素的布局规格（设计单位 u，基准 844×390 横屏）。样式里的位置与尺寸取自这份规格，
// 布局测试按同一份数字量面积与中央区域，所以改布局只改这里。
// 常驻元素只放在上边一条和左右两侧，中央 60% 区域留给世界；技能区（P1-C10）放在下方两侧，另行登记。
export type HudAnchor = "top-left" | "top-center" | "top-right";

export interface HudRect {
  readonly id: string;
  readonly anchor: HudAnchor;
  /** top-left、top-right 是离所在边的偏移；top-center 是相对居中位置的水平偏移（0 为居中）。 */
  readonly x: number;
  readonly y: number;
  readonly w: number;
  readonly h: number;
  /** 常驻的可点按钮（必须不小于 44×44）。 */
  readonly interactive: boolean;
  /** 只在特定状态出现（如断线横幅），不算常驻，不计入常态遮挡与中央区域检查。 */
  readonly transient?: boolean;
}

export const HUD_LAYOUT: readonly HudRect[] = [
  { id: "self", anchor: "top-left", x: 12, y: 12, w: 156, h: 68, interactive: false },
  { id: "safe-zone", anchor: "top-left", x: 12, y: 84, w: 124, h: 28, interactive: false },
  { id: "self-status", anchor: "top-left", x: 12, y: 116, w: 156, h: 24, interactive: false },
  { id: "target", anchor: "top-center", x: -24, y: 12, w: 208, h: 64, interactive: false },
  { id: "target-cycle", anchor: "top-center", x: 106, y: 12, w: 44, h: 44, interactive: true },
  { id: "minimap", anchor: "top-right", x: 12, y: 12, w: 96, h: 96, interactive: false },
  { id: "settings", anchor: "top-right", x: 12, y: 112, w: 44, h: 44, interactive: true },
  { id: "net", anchor: "top-right", x: 60, y: 112, w: 48, h: 44, interactive: false },
  { id: "net-banner", anchor: "top-center", x: 0, y: 84, w: 232, h: 44, interactive: true, transient: true },
];

export interface PlacedRect {
  readonly id: string;
  readonly left: number;
  readonly top: number;
  readonly right: number;
  readonly bottom: number;
  readonly interactive: boolean;
}

export function placeRects(rects: readonly HudRect[], viewW: number): readonly PlacedRect[] {
  return rects.map((r) => {
    const left = r.anchor === "top-left" ? r.x : r.anchor === "top-right" ? viewW - r.x - r.w : viewW / 2 - r.w / 2 + r.x;
    return { id: r.id, left, top: r.y, right: left + r.w, bottom: r.y + r.h, interactive: r.interactive };
  });
}

export function rectById(id: string): HudRect {
  const rect = HUD_LAYOUT.find((r) => r.id === id);
  if (!rect) throw new Error(`hud layout has no rect ${id}`);
  return rect;
}
