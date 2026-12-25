// 停靠窗口对（仓库 + 背包、商店 + 背包）的窗口尺寸（窗口规格 5、7，1920×1080 下 1 单位 = 1 像素）：宽度按格子列数算死。
// 格子 44、格距 4、内容区留白 16 与 tokens.css 的 --win-slot、--win-slot-gap、--win-pad 一致。

/** 仓库 10 列 × 8 行可见，背包 8 列 × 9 行可见（规格 5）。 */
export const WH_GRID = { cols: 10, rows: 8 } as const;
export const BAG_GRID = { cols: 8, rows: 9 } as const;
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

/** 两扇窗同高，按较高的背包（工具条 + 9 行 + 一行说明的余量）算。商店窗口宽 760（四档的 L，WINDOW_SPEC 第 13 节）。 */
export const DOCK = {
  warehouseW: windowWidth(WH_GRID.cols),
  shopW: 760,
  bagW: windowWidth(BAG_GRID.cols),
  h: TITLE_H + PAD * 2 + TOOLBAR_H + SECTION_GAP + gridSpan(BAG_GRID.rows) + SECTION_GAP,
} as const;
