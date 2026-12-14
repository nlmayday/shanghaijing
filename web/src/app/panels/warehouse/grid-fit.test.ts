// 格子区按整行定高（总指挥 2026-12-14：最后一行不能被切）：可用高度里放得下几整行就给几行的高度。
import { describe, expect, it } from "vitest";
import { wholeRowsHeight } from "./grid-fit";

describe("格子区整行高度", () => {
  it("可用高度里放整行：行高 44、行距 4，170 放得下 3 行（44×3+4×2=140）", () => {
    expect(wholeRowsHeight(170, 44, 4)).toBe(140);
  });
  it("刚好整行时不少一行", () => {
    expect(wholeRowsHeight(140, 44, 4)).toBe(140);
  });
  it("至少给一行（可用高度不够一行也不缩成 0）", () => {
    expect(wholeRowsHeight(20, 44, 4)).toBe(44);
  });
  it("尺寸还没量出来（0）时不限高", () => {
    expect(wholeRowsHeight(0, 44, 4)).toBeNull();
    expect(wholeRowsHeight(170, 0, 4)).toBeNull();
  });
});
