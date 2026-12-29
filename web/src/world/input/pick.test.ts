import { describe, expect, it } from "vitest";
import { pickEntity } from "./pick";

const BOX = { halfWidthPx: 20, heightPx: 60 };

describe("屏幕点选", () => {
  it("点在命中框内选中，框外不选", () => {
    const c = [{ id: 1n, sx: 100, sy: 200 }];
    expect(pickEntity(c, { sx: 110, sy: 170 }, BOX)).toBe(1n);
    expect(pickEntity(c, { sx: 130, sy: 170 }, BOX)).toBeNull();
    expect(pickEntity(c, { sx: 100, sy: 210 }, BOX)).toBeNull();
  });

  it("重叠时取脚底更靠前的实体", () => {
    const c = [{ id: 1n, sx: 100, sy: 200 }, { id: 2n, sx: 105, sy: 215 }];
    expect(pickEntity(c, { sx: 102, sy: 190 }, BOX)).toBe(2n);
  });

  // 2026-12-29 实跑：点在 NPC 脚底（含像素取整落到脚底下一两像素）当成点地，站在 NPC 身上时尤其点不开；脚底下留一点余量。
  it("footSlackPx：脚底以下这么多像素内也算命中，再往下不算", () => {
    const c = [{ id: 1n, sx: 100, sy: 200 }];
    const box = { ...BOX, footSlackPx: 8 };
    expect(pickEntity(c, { sx: 100, sy: 200 }, box)).toBe(1n);
    expect(pickEntity(c, { sx: 100, sy: 207 }, box)).toBe(1n);
    expect(pickEntity(c, { sx: 100, sy: 209 }, box)).toBeNull();
  });
});
