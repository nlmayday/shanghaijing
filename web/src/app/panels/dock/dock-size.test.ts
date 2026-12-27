import { describe, expect, it } from "vitest";
import { DOCK, DOCK_GAP, dockedBagAt } from "./dock-size";

describe("停靠背包的落点（窗口规格 7；总指挥 2026-12-28 窗口不出视口）", () => {
  it("放得下时停在左边窗口右侧，隔一个间距、顶边对齐", () => {
    expect(dockedBagAt({ x: 100, y: 120, w: 524 }, 1920)).toEqual({ x: 100 + 524 + DOCK_GAP, y: 120 });
  });

  it("右边放不下（1280 宽下商店 760 + 背包）时收回视口里，右缘贴视口右缘，宁可压住左边窗口的边缘几像素", () => {
    expect(dockedBagAt({ x: 0, y: 120, w: 760 }, 1280)).toEqual({ x: 1280 - DOCK.bagW, y: 120 });
  });
});
