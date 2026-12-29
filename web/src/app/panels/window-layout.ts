// 系统窗口的尺寸与默认落点（固定 CSS 像素，与 hud-layout.ts 同一套数字；落点按真实窗口大小算，最小支持 1280×720）。
// 落点避开常驻 HUD：角色窗口在左上角色状态列（含状态图标、安全区标记）下方；背包在右上小地图与设置、网络下方，
// 并整块落在技能栏右边，不压底部技能栏；境界与功法窗口（角色页）与角色窗口同一落点；仓库（仓库与背包两栏并排）、商店、地图与设置水平居中，在目标框下方、技能栏上方；任务窗口在左侧中部任务追踪的右边。改 HUD 布局时 window-layout.test.ts 会检查是否还避得开。
import { DOCK, DOCK_GAP } from "./dock/dock-size";
import { HUD_LAYOUT, placeRects, type PlacedRect } from "./hud/hud-layout";
import { windowScale } from "../../ui/window-scale";

export { windowScale };

/** 最小支持的窗口（PC 1280×720）：没给窗口大小时按它算。 */
export const HUD_DESIGN = { width: 1280, height: 720 } as const;

export interface ViewSize {
  readonly width: number;
  readonly height: number;
}

export const WINDOW_IDS = ["character", "bag", "warehouse", "realm", "shop", "quest", "map", "settings", "npc", "teleport"] as const;
export type WindowId = (typeof WINDOW_IDS)[number];

/**
 * 默认落点允许盖住的常驻 HUD 元素（登记例外）：角色页（角色、境界与功法）从左上打开，会盖住左侧中部的任务追踪。
 * 1280 宽放不下“追踪、角色窗口、背包”三者并排；04_ux/02 §3 允许战斗中保留角色查看与任务追踪，关窗即恢复。
 */
/** 小地图左侧那一列按钮（缩放、世界地图、回城、切换目标）。 */
const MAP_BUTTON_IDS = ["map-zoom-in", "map-zoom-out", "map-world", "recall", "target-cycle"] as const;

// 状态图标两行格（总指挥 2026-12-29 放大后移到自身框下方、与任务追踪同宽）：能盖住任务追踪的窗口同样能盖住它。
export const WINDOW_MAY_COVER: Readonly<Partial<Record<WindowId, readonly string[]>>> = {
  // 1280 下窗口缩到 0.8 后（巡检 2026-12-29）角色、境界、设置、仓库、商店都不再压聊天框，商店也不再压小地图与地图信息。
  character: ["quest-tracker", "self-status"],
  // 安全边距改 16 后聊天框右移 6（04_ux/02 §2，总指挥 2026-12-26）：1280 宽下居中的设置窗口（560）左下角盖住聊天框右上角约 16 像素，与境界窗口同理。
  // DEC-2026-167：小地图左侧一列地图按钮与角色窗口（700 宽）之间放不下背包（340 宽），背包打开时盖住这一列。
  bag: [...MAP_BUTTON_IDS],
  // 方案 C 第三轮聊天框加宽（约 440 像素），居中的大窗口左下角会盖住它的右上角一小块。
  // 仓库连同停靠的背包约 960 宽（窗口规格 7），1280 宽下居中时盖住左侧任务追踪的右缘和小地图左侧的按钮列（与背包同，DEC-2026-167）；在仓库 NPC 处存取时可以接受。
  warehouse: ["quest-tracker", "self-status", "map-zoom-in", "map-zoom-out", "map-world", "recall", "target-cycle"],
  // 商店连同停靠的背包约 1196 宽（商店 L 档 760 + 背包），与仓库同理（总指挥 2026-12-16 接受系统窗口在 1280 下盖住这些 HUD）；1280 下还压住小地图左缘与地图信息。
  shop: ["quest-tracker", "self-status", "map-zoom-in", "map-zoom-out", "map-world", "recall", "target-cycle"],
  // 地图窗口 XL 档 960（四档，总指挥 2026-12-25）：1280 宽下居中时与仓库同理，盖住任务追踪右缘与小地图左侧的按钮列。
  map: ["chat", "quest-tracker", "self-status", ...MAP_BUTTON_IDS],
};

export interface DesignRect {
  readonly x: number;
  readonly y: number;
  readonly w: number;
  readonly h: number;
}

/** 窗口尺寸（像素）。 */
export const WINDOW_SIZE: Readonly<Record<WindowId, { readonly w: number; readonly h: number }>> = {
  /** M 档 560（窗口宽度四档，WINDOW_SPEC 第 13 节）；原注 700 宽：右边留给背包（背包在小地图左边、两窗并排不重叠，总指挥 2026-12-02）。 */
  character: { w: 560, h: 500 },
  /** 背包高度拿到目标框下沿到技能栏上方的整段（bagHeight），格子区 1080 下至少 5 行、720 下至少 4 行。 */
  // 宽度取背包实际渲染宽度（10 列，dock-size），不另写一个数：两者不一致时落点算窄了，背包向右盖住小地图（总指挥 2026-12-28）。
  bag: { w: DOCK.bagW, h: 544 },
  /** 仓库连同停靠在右侧的背包一起算宽（窗口规格 7，warehouse-size.ts）：居中的是这一对窗口。 */
  warehouse: { w: DOCK.warehouseW + DOCK_GAP + DOCK.bagW, h: DOCK.h },
  /** 境界与功法定高，宽 M 档 560（总指挥 2026-12-25 四档；原 720）×500，两页同尺寸（窗口规格 2）。 */
  realm: { w: 560, h: 500 },
  /** 商店连同停靠在右侧的背包一起算（窗口规格 7，dock-size.ts）：760（L 档）+ 8 + 背包宽，与仓库同高。 */
  shop: { w: DOCK.shopW + DOCK_GAP + DOCK.bagW, h: DOCK.h },
  /** 任务窗口按内容定高：h 是最大高度。 */
  quest: { w: 760, h: 452 },
  /** 地图窗口（世界地图、区域地图两个标签页）定高：两页同一大小，切页不跳。 */
  map: { w: 960, h: 640 },
  /** 设置窗口（P2-C11）定高：五个标签页同一大小，切页不跳。 */
  settings: { w: 560, h: 480 },
  /** NPC 服务菜单（P2-C14）按内容定高：h 是最大高度。 */
  npc: { w: 560, h: 360 },
  /** 区域传送目的地列表（P2-C10）按内容定高：h 是最大高度。 */
  teleport: { w: 360, h: 420 },
};

/** 与 HUD 边缘、HUD 元素之间留的空隙（像素）。 */
const EDGE = 16;
const GAP = 8;

const placedAt = (view: ViewSize): readonly PlacedRect[] =>
  placeRects(
    HUD_LAYOUT.filter((r) => r.transient !== true),
    view.width,
    view.height,
  );

const SKILL_BAR_IDS: readonly string[] = HUD_LAYOUT.filter((r) => r.id.startsWith("skill-") && r.transient !== true).map((r) => r.id);

/** 技能栏上沿再留一道空隙：窗口底边不越过这里（NPC 菜单等贴着世界物体放的窗口也按它夹，总指挥 2026-12-28）。 */
export function skillBarTop(view: ViewSize): number {
  return Math.min(...placedAt(view).filter((r) => SKILL_BAR_IDS.includes(r.id)).map((r) => r.top)) - GAP;
}

/** 默认落点（像素，按窗口 view 算）。 */
export function defaultWindowRect(id: WindowId, view: ViewSize = HUD_DESIGN): DesignRect {
  const scale = windowScale(view);
  const w = WINDOW_SIZE[id].w * scale;
  const h = WINDOW_SIZE[id].h * scale;
  const hud = placedAt(view);
  const pick = (ids: readonly string[]): readonly PlacedRect[] => hud.filter((r) => ids.includes(r.id));
  const bottomOf = (ids: readonly string[]): number => Math.max(...pick(ids).map((r) => r.bottom));
  const rightOf = (ids: readonly string[]): number => Math.max(...pick(ids).map((r) => r.right));
  const leftOf = (ids: readonly string[]): number => Math.min(...pick(ids).map((r) => r.left));
  const barTop = skillBarTop(view);
  // 系统窗口统一一条默认顶线：自身框、安全区标记与目标框的下沿（总指挥 2026-12-16：同时开时顶边对齐）。
  // 状态图标两行格（总指挥 2026-12-29）在自身框正下方、只占左侧一列，与任务追踪同样处理：不压低顶线，左侧窗口可以盖住它。
  const topLine = bottomOf(["self", "safe-zone", "target"]) + GAP;
  if (id === "character") return { x: EDGE, y: topLine, w, h: Math.min(h, barTop - topLine) };
  // 仓库、商店、地图、设置、NPC 服务菜单、区域传送水平居中，在自身框与目标框下方，高度不超过技能底座上方。
  // 境界与功法第一次打开也居中（总指挥 2026-12-16：开在左上挨着头像与目标框不好），拖动后由窗口记住位置。
  // 居中但不越过小地图与它左侧那列按钮（总指挥 2026-12-28：窗口式面板默认位置要避开小地图与右上角按钮列）：放不下就往左挪，最多挪到左缘；
  // 连左缘都放不下（1280 宽下商店连停靠背包 1292）时按视口宽算，停靠的背包自己收回视口里（DockedBag）。
  if (id === "realm" || id === "warehouse" || id === "shop" || id === "map" || id === "settings" || id === "npc" || id === "teleport") {
    const limit = leftOf(["minimap", ...MAP_BUTTON_IDS]) - GAP;
    const x = Math.max(0, Math.min((view.width - w) / 2, limit - w));
    return { x, y: topLine, w: Math.min(w, view.width - x), h: Math.min(h, barTop - topLine) };
  }
  // 任务窗口在自身框与任务追踪右边、目标框下方，不盖住追踪（看日志时追踪仍可见）。
  if (id === "quest") return { x: rightOf(["self", "self-status", "safe-zone", "quest-tracker"]) + GAP, y: topLine, w, h: Math.min(h, barTop - topLine) };
  // 背包：小地图左边，顶边与其他系统窗口同一条线，向下到技能底座上方（总指挥 2026-12-02、12-16；DEC-2026-167 后盖住小地图左侧的按钮列）。
  // 顶线下移后背包会压到小地图左侧的按钮列：让开这一列（总指挥 2026-12-16）；1280 宽下放不下时仍允许盖住（DEC-2026-167）。
  const clear = leftOf(["minimap", ...MAP_BUTTON_IDS]) - GAP - w;
  const x = clear >= EDGE + WINDOW_SIZE.character.w * scale + GAP ? clear : leftOf(["minimap"]) - GAP - w;
  return { x, y: topLine, w, h: Math.min(h, barTop - topLine) };
}

/** 窗口在视口里的左上角（像素取整）：固定像素，落点按真实窗口大小算。 */
export function windowOrigin(id: WindowId, view: ViewSize): { readonly x: number; readonly y: number } {
  const r = defaultWindowRect(id, view);
  return { x: Math.round(r.x), y: Math.round(r.y) };
}

/**
 * 定高窗口的高度（设计单位，向下取整）：规格高度与“顶线到技能栏上方”取小（总指挥 2026-12-28：1280 下不压技能栏，正文区滚动）。
 * 窗口整体按 windowScale 缩放，所以把屏幕像素除回设计单位。
 */
export function windowHeight(id: WindowId, view: ViewSize): number {
  return Math.floor(defaultWindowRect(id, view).h / windowScale(view));
}

/** 当前浏览器视口里的渲染高度；内嵌（样张页、预览）照规格高度。 */
export function liveWindowHeight(id: WindowId, inline: boolean): number {
  return inline || typeof window === "undefined" ? WINDOW_SIZE[id].h : windowHeight(id, { width: window.innerWidth, height: window.innerHeight });
}
