import { describe, expect, it } from "vitest";
import { hasMoreBelow } from "./more-below";

describe("下方还有内容（滚动区底部渐隐的开关）", () => {
  it("内容没超出：没有", () => {
    expect(hasMoreBelow({ scrollHeight: 300, clientHeight: 300, scrollTop: 0 })).toBe(false);
  });
  it("超出且没滚到底：有；滚到底（容 1 像素误差）：没有", () => {
    expect(hasMoreBelow({ scrollHeight: 500, clientHeight: 300, scrollTop: 0 })).toBe(true);
    expect(hasMoreBelow({ scrollHeight: 500, clientHeight: 300, scrollTop: 199.5 })).toBe(false);
  });
});
