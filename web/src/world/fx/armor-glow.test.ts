// 霸体光晕的呼吸透明度：在配置的上下限之间来回，不超出。
import { describe, expect, it } from "vitest";
import config from "./fx-config.json";
import { armorAlpha } from "./armor-glow";

describe("霸体光晕", () => {
  it("透明度在 alphaLow 与 alphaHigh 之间呼吸", () => {
    const xs = Array.from({ length: 50 }, (_, i) => armorAlpha(i * 31));
    expect(Math.min(...xs)).toBeGreaterThanOrEqual(config.armor.alphaLow - 1e-9);
    expect(Math.max(...xs)).toBeLessThanOrEqual(config.armor.alphaHigh + 1e-9);
    expect(Math.max(...xs) - Math.min(...xs)).toBeGreaterThan(0.2);
  });
});
