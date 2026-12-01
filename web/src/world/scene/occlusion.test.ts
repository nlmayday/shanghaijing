import { describe, expect, it } from "vitest";
import config from "../render-config.json";
import { occludersOf, occlusionAlpha, type OccluderBox } from "./occlusion";

const HUMAN = { halfWidthPx: 17, heightPx: 64 };
const self: OccluderBox = { id: "self", x: 20, y: 20, ...HUMAN };

describe("遮挡半透明：挡住自己的、画在自己前面的大物体变半透明（只是画面）", () => {
  it("脚底更靠近镜头、屏幕包围框与自己相交的才算", () => {
    const big = { halfWidthPx: 60, heightPx: 150 };
    const front: OccluderBox = { id: "front", x: 19, y: 19.5, ...big };
    const behind: OccluderBox = { id: "behind", x: 21, y: 21, ...big };
    const aside: OccluderBox = { id: "aside", x: 16, y: 23, ...HUMAN };
    expect([...occludersOf(self, [front, behind, aside], 8)]).toEqual(["front"]);
  });

  it("矮的东西在前面但够不着自己的身体：不算", () => {
    const stump: OccluderBox = { id: "stump", x: 18, y: 18, halfWidthPx: 20, heightPx: 10 };
    expect(occludersOf(self, [stump], 8).size).toBe(0);
  });

  it("离自己超过 nearM 米的不检查（每帧只看身边少量对象）", () => {
    const tall: OccluderBox = { id: "tower", x: 5, y: 5, halfWidthPx: 200, heightPx: 2000 };
    expect(occludersOf(self, [tall], 8).size).toBe(0);
    expect(occludersOf(self, [tall], 30).has("tower")).toBe(true);
  });

  it("透明度取配置，不挡时为 1", () => {
    expect(occlusionAlpha(true)).toBe(config.occlusion.alpha);
    expect(occlusionAlpha(false)).toBe(1);
    expect(config.occlusion.alpha).toBeGreaterThan(0);
    expect(config.occlusion.alpha).toBeLessThan(1);
  });
});
