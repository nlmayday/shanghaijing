import { describe, expect, it } from "vitest";
import { DOCK, DOCK_GAP, dockedBagAt } from "./dock-size";

describe("停靠背包的落点（窗口规格 7；总指挥 2026-12-28 窗口不出视口）", () => {
  it("放得下时停在左边窗口右侧，隔一个间距、顶边对齐", () => {
    expect(dockedBagAt({ x: 100, y: 120, w: 524 }, 1920)).toEqual({ x: 100 + 524 + DOCK_GAP, y: 120 });
  });

  it("右边放不下（1280 宽下商店 760 + 背包）时收回视口里，右缘贴视口右缘，宁可压住左边窗口的边缘几像素", () => {
    expect(dockedBagAt({ x: 0, y: 120, w: 760 }, 1280)).toEqual({ x: 1280 - DOCK.bagW, y: 120 });
  });

  // 巡检 2026-12-29：1280 下窗口整体缩到 0.8，左边窗口的宽度、间距与背包宽都按缩放后的屏幕像素算。
  it("给了缩放：按缩放后的宽度停靠，1280 下商店加背包放得下，不再压住商店", () => {
    expect(dockedBagAt({ x: 48, y: 100, w: 760 }, 1280, 0.8)).toEqual({ x: 48 + (760 + DOCK_GAP) * 0.8, y: 100 });
    expect(dockedBagAt({ x: 600, y: 100, w: 760 }, 1280, 0.8)).toEqual({ x: 1280 - DOCK.bagW * 0.8, y: 100 });
  });
});
