// 停靠窗口对（仓库 + 背包、商店 + 背包）的窗口尺寸（窗口规格 5、7，1920×1080 下 1 单位 = 1 像素）：宽度按格子列数算死。
// 格子 44、格距 4、内容区留白 16 与 tokens.css 的 --win-slot、--win-slot-gap、--win-pad 一致。

/**
 * 列数整除格数（总指挥 2026-12-26：60 格按 8 列排最后一行只有 4 格，像缺了一块）。背包 60 起、每次 +10、付费 +30，
 * 仓库 120 起、+20、+60，账号仓库 40、+40：都是 10 的倍数，所以两边都 10 列。仓库 8 行可见，背包 7 行可见（60 格整 6 行）。
 */
export const WH_GRID = { cols: 10, rows: 8 } as const;
export const BAG_GRID = { cols: 10, rows: 7 } as const;
/** 两扇窗口的间隔（规格 7）。 */
export const DOCK_GAP = 8;

const SLOT = 44;
const SLOT_GAP = 4;
const PAD = 16;
const SCROLL_GUTTER = 16;
const TITLE_H = 46;
const TOOLBAR_H = 32;
const SECTION_GAP = 8;

const gridSpan = (n: number): number => n * SLOT + (n - 1) * SLOT_GAP;
const windowWidth = (cols: number): number => gridSpan(cols) + SCROLL_GUTTER + PAD * 2;

/** 两扇窗同高，按两边较多的可见行（工具条 + 行数 + 一行说明的余量）算。商店窗口宽 760（四档的 L，WINDOW_SPEC 第 13 节）。 */
export const DOCK = {
  warehouseW: windowWidth(WH_GRID.cols),
  shopW: 760,
  bagW: windowWidth(BAG_GRID.cols),
  h: TITLE_H + PAD * 2 + TOOLBAR_H + SECTION_GAP + gridSpan(Math.max(BAG_GRID.rows, WH_GRID.rows)) + SECTION_GAP,
} as const;

/** 停靠背包的左上角：停在左边窗口右侧隔一个间距；右边放不下时收回视口里（右缘贴视口右缘，可能压住左边窗口的边缘几像素）。 */
export function dockedBagAt(beside: { readonly x: number; readonly y: number; readonly w: number }, viewWidth: number, scale = 1): { readonly x: number; readonly y: number } {
  // 宽度与间距是设计单位，窗口整体按 scale 缩放（巡检 2026-12-29）：换成屏幕像素再停靠。
  const x = Math.min(beside.x + (beside.w + DOCK_GAP) * scale, viewWidth - DOCK.bagW * scale);
  return { x: Math.max(0, x), y: beside.y };
}
