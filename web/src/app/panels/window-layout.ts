// 系统窗口的尺寸与默认落点（设计单位，HUD 的 1280×720 设计视口，与 hud-layout.ts 同一套数字）。
// 落点避开常驻 HUD：角色窗口在左上角色状态列（含状态图标、安全区标记）下方；背包在右上小地图与设置、网络下方，
// 并整块落在技能栏右边，不压底部技能栏；境界与功法窗口（角色页）与角色窗口同一落点；仓库（仓库与背包两栏并排）、商店、地图与设置水平居中，在目标框下方、技能栏上方；任务窗口在左侧中部任务追踪的右边。改 HUD 布局时 window-layout.test.ts 会检查是否还避得开。
import { HUD_LAYOUT, placeRects, type PlacedRect } from "./hud/hud-layout";

export const HUD_DESIGN = { width: 1280, height: 720 } as const;

export const WINDOW_IDS = ["character", "bag", "warehouse", "realm", "shop", "quest", "map", "settings"] as const;
export type WindowId = (typeof WINDOW_IDS)[number];

/**
 * 默认落点允许盖住的常驻 HUD 元素（登记例外）：角色页（角色、境界与功法）从左上打开，会盖住左侧中部的任务追踪。
 * 1280 宽放不下“追踪、角色窗口、背包”三者并排；04_ux/02 §3 允许战斗中保留角色查看与任务追踪，关窗即恢复。
 */
export const WINDOW_MAY_COVER: Readonly<Partial<Record<WindowId, readonly string[]>>> = {
  character: ["quest-tracker", "chat"],
  realm: ["quest-tracker", "chat"],
  // DEC-2026-167：小地图左侧一列地图按钮与角色窗口（700 宽）之间放不下背包（340 宽），背包打开时盖住这一列。
  bag: ["map-zoom-in", "map-zoom-out", "map-world", "recall"],
  // 方案 C 第三轮聊天框加宽（约 440 像素），居中的大窗口左下角会盖住它的右上角一小块。
  warehouse: ["chat"],
  shop: ["chat"],
  map: ["chat"],
};

export interface DesignRect {
  readonly x: number;
  readonly y: number;
  readonly w: number;
  readonly h: number;
}

/** 窗口尺寸（设计单位）。 */
export const WINDOW_SIZE: Readonly<Record<WindowId, { readonly w: number; readonly h: number }>> = {
  /** 700 宽：右边留给背包（背包在小地图左边、两窗并排不重叠，总指挥 2026-12-02）。 */
  character: { w: 700, h: 452 },
  /** 背包高度拿到目标框下沿到技能栏上方的整段（bagHeight），格子区 1080 下至少 5 行、720 下至少 4 行。 */
  bag: { w: 340, h: 544 },
  warehouse: { w: 700, h: 544 },
  realm: { w: 720, h: 452 },
  /** 商店按内容定高：h 是最大高度（默认落点按它避开 HUD）。 */
  shop: { w: 680, h: 520 },
  /** 任务窗口按内容定高：h 是最大高度。 */
  quest: { w: 680, h: 452 },
  /** 地图窗口（世界地图、区域地图两个标签页）定高：两页同一大小，切页不跳。 */
  map: { w: 720, h: 520 },
  /** 设置窗口（P2-C11）定高：五个标签页同一大小，切页不跳。 */
  settings: { w: 640, h: 480 },
};

/** 与 HUD 边缘、HUD 元素之间留的空隙（设计单位）。 */
const EDGE = 16;
const GAP = 8;

const placed = (): readonly PlacedRect[] =>
  placeRects(
    HUD_LAYOUT.filter((r) => r.transient !== true),
    HUD_DESIGN.width,
    HUD_DESIGN.height,
  );

const bottomOf = (ids: readonly string[]): number => Math.max(...placed().filter((r) => ids.includes(r.id)).map((r) => r.bottom));
const rightOf = (ids: readonly string[]): number => Math.max(...placed().filter((r) => ids.includes(r.id)).map((r) => r.right));
const leftOf = (ids: readonly string[]): number => Math.min(...placed().filter((r) => ids.includes(r.id)).map((r) => r.left));
const topOf = (ids: readonly string[]): number => Math.min(...placed().filter((r) => ids.includes(r.id)).map((r) => r.top));
const SKILL_BAR_IDS: readonly string[] = HUD_LAYOUT.filter((r) => r.id.startsWith("skill-") && r.transient !== true).map((r) => r.id);

/** 默认落点（设计单位）。 */
export function defaultWindowRect(id: WindowId): DesignRect {
  const { w, h } = WINDOW_SIZE[id];
  const barTop = topOf(SKILL_BAR_IDS) - GAP;
  // 境界与功法属于角色页（04_ux/02 §4.3），与角色窗口同一落点。
  if (id === "character" || id === "realm") return { x: EDGE, y: bottomOf(["self", "self-status", "safe-zone"]) + GAP, w, h };
  // 仓库与商店都从服务 NPC 打开，水平居中；高度不超过技能底座上方（DEC-2026-167 双排底座更高）。
  if (id === "warehouse" || id === "shop" || id === "map" || id === "settings") {
    // 居中的窗口与左上的自身框面板横向相交（方案 C 第三轮自身框加大），落在它下方。
    const y = bottomOf(["target", "target-cycle", "self"]) + GAP;
    return { x: (HUD_DESIGN.width - w) / 2, y, w, h: Math.min(h, barTop - y) };
  }
  // 任务窗口在自身框与任务追踪右边、目标框下方，不盖住追踪（看日志时追踪仍可见）。
  if (id === "quest") return { x: rightOf(["self", "self-status", "safe-zone", "quest-tracker"]) + GAP, y: bottomOf(["target", "target-cycle"]) + GAP, w, h };
  // 背包：小地图左边、地图名牌下方，向下到技能底座上方（总指挥 2026-12-02；DEC-2026-167 后盖住小地图左侧的按钮列）。
  const top = bottomOf(["map-name", "net"]) + GAP;
  return { x: leftOf(["minimap"]) - GAP - w, y: top, w, h: Math.min(h, barTop - top) };
}

/** 设计单位换成视口像素（HUD 按窗口等比缩放：min(宽/1280, 高/720)）。 */
export function designToViewport(r: DesignRect, view: { readonly width: number; readonly height: number }): { readonly x: number; readonly y: number } {
  const scale = Math.min(view.width / HUD_DESIGN.width, view.height / HUD_DESIGN.height);
  return { x: Math.round(r.x * scale), y: Math.round(r.y * scale) };
}
