// 序列帧图集的实际身体框（P2-C21 遮挡修正）：图集格子带大量透明留白，遮挡判断要用每帧不透明像素的包围框，不能用整格。
import { describe, expect, it } from "vitest";
import { screenToWorld, worldCircleRadiiPx, worldToScreen } from "../projection";
import { occludersOf, type OccluderBox } from "../scene/occlusion";
import { bodyBoxes, bodyExtent, frameKey, opaqueBox } from "./atlas-body";
import type { FrameRect } from "./flare-sprite";

/** 一张 2 格宽的图集（格 288×256，锚点 (144,228)），第 0 格画一块 88×108 的“身体”，第 1 格全透明。 */
const CELL: FrameRect = [0, 0, 288, 256, 144, 228];
const EMPTY: FrameRect = [288, 0, 288, 256, 144, 228];
const SHEET_W = 576;
function sheet(): Uint8ClampedArray {
  const data = new Uint8ClampedArray(SHEET_W * 256 * 4);
  for (let y = 120; y < 228; y += 1) for (let x = 100; x < 188; x += 1) data[(y * SHEET_W + x) * 4 + 3] = 255;
  // 一点几乎透明的杂点（描边外的抗锯齿残留）不算身体。
  data[(10 * SHEET_W + 10) * 4 + 3] = 4;
  return data;
}

describe("不透明像素包围框", () => {
  it("相对格子左上角，右、下为开区间；几乎透明的像素不算", () => {
    expect(opaqueBox(sheet(), SHEET_W, CELL)).toEqual({ left: 100, top: 120, right: 188, bottom: 228 });
  });

  it("全透明的格子没有身体框", () => {
    expect(opaqueBox(sheet(), SHEET_W, EMPTY)).toBeNull();
  });

  it("一次算好用到的各帧，按格子位置查", () => {
    const boxes = bodyBoxes(sheet(), SHEET_W, [CELL, EMPTY, CELL]);
    expect(boxes.size).toBe(2);
    expect(boxes.get(frameKey(CELL))).toEqual({ left: 100, top: 120, right: 188, bottom: 228 });
    expect(boxes.get(frameKey(EMPTY))).toBeNull();
  });

  it("身体框换成遮挡用的范围：左右取离锚点远的一侧，高取锚点以上，乘显示比例", () => {
    expect(bodyExtent({ left: 100, top: 120, right: 188, bottom: 228 }, CELL, 0.5)).toEqual({ halfWidthPx: 22, heightPx: 54 });
    expect(bodyExtent({ left: 130, top: 120, right: 200, bottom: 228 }, CELL, 1)).toEqual({ halfWidthPx: 56, heightPx: 108 });
  });
});

describe("遮挡变半透明按身体框判断", () => {
  const self: OccluderBox = { id: "self", x: 0, y: 0, halfWidthPx: worldCircleRadiiPx(0.4).rx, heightPx: -worldToScreen({ x: 0, y: 0, z: 1.75 }).sy };
  const body = bodyExtent({ left: 100, top: 120, right: 188, bottom: 228 }, CELL, 0.5);
  const cell = { halfWidthPx: (CELL[2] / 2) * 0.5, heightPx: CELL[5] * 0.5 };
  /** 放在玩家屏幕位置偏 (dsx, dsy) 像素处的怪（dsy > 0 是在玩家前方）。 */
  const at = (dsx: number, dsy: number, extent: { halfWidthPx: number; heightPx: number }): OccluderBox => ({ id: "m", ...screenToWorld(dsx, dsy), ...extent });

  it("贴身站在玩家前方、横向偏半格的怪不淡化（按整格判断时会误淡化）", () => {
    expect(occludersOf(self, [at(60, 10, cell)], 8).has("m")).toBe(true);
    expect(occludersOf(self, [at(60, 10, body)], 8).has("m")).toBe(false);
  });

  it("真正挡在玩家身前的怪仍然淡化", () => {
    expect(occludersOf(self, [at(10, 20, body)], 8).has("m")).toBe(true);
  });

  it("站在玩家身后的怪不淡化", () => {
    expect(occludersOf(self, [at(10, -20, body)], 8).has("m")).toBe(false);
  });
});
