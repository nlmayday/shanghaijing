import { describe, expect, it } from "vitest";
import { HUD_LAYOUT, placeRects, type PlacedRect } from "./hud-layout";

// 设计视口：844×390 手机横屏；PC 同一套界面放大，1280×720 时 u=1.333，等价于 960×540 的设计单位视口。
const VIEWPORTS = [
  { name: "844×390", w: 844, h: 390 },
  { name: "960×540（PC 1280×720）", w: 960, h: 540 },
] as const;

const MAX_COVER_RATIO = 0.35;
const CENTER_FRACTION = 0.6;
const TOUCH_MIN = 44;

/** 并集面积：按整数格栅格化，重叠不重复计。 */
function unionArea(rects: readonly PlacedRect[], w: number, h: number): number {
  let covered = 0;
  for (let y = 0; y < h; y += 1) {
    for (let x = 0; x < w; x += 1) {
      if (rects.some((r) => x >= r.left && x < r.right && y >= r.top && y < r.bottom)) covered += 1;
    }
  }
  return covered;
}

function centerOf(w: number, h: number): { left: number; top: number; right: number; bottom: number } {
  const mx = (w * (1 - CENTER_FRACTION)) / 2;
  const my = (h * (1 - CENTER_FRACTION)) / 2;
  return { left: mx, top: my, right: w - mx, bottom: h - my };
}

const intersects = (a: PlacedRect, b: { left: number; top: number; right: number; bottom: number }): boolean =>
  a.left < b.right && a.right > b.left && a.top < b.bottom && a.bottom > b.top;

describe("布局规格", () => {
  it("包含自身状态、目标框、目标切换、安全区标识、小地图、网络与设置；网络横幅是临时元素", () => {
    expect(HUD_LAYOUT.map((r) => r.id).sort()).toEqual(["minimap", "net", "net-banner", "safe-zone", "self", "self-status", "settings", "target", "target-cycle"].sort());
    expect(HUD_LAYOUT.filter((r) => r.transient === true).map((r) => r.id)).toEqual(["net-banner"]);
  });

  it("placeRects 把锚点偏移换算成绝对矩形", () => {
    const placed = placeRects(
      [
        { id: "a", anchor: "top-left", x: 10, y: 20, w: 30, h: 40, interactive: false },
        { id: "b", anchor: "top-right", x: 5, y: 6, w: 50, h: 60, interactive: false },
        { id: "c", anchor: "top-center", x: -10, y: 2, w: 100, h: 10, interactive: true },
      ],
      800,
    );
    expect(placed).toEqual([
      { id: "a", left: 10, top: 20, right: 40, bottom: 60, interactive: false },
      { id: "b", left: 745, top: 6, right: 795, bottom: 66, interactive: false },
      { id: "c", left: 340, top: 2, right: 440, bottom: 12, interactive: true },
    ]);
  });
});

describe.each(VIEWPORTS)("HUD 布局测量：$name", ({ w, h }) => {
  // 临时元素（网络横幅）只在断线时出现，不算常驻。
  const placed = placeRects(
    HUD_LAYOUT.filter((r) => r.transient !== true),
    w,
  );

  it("常态遮挡面积不超过屏幕的 35%", () => {
    expect(placed.length).toBeGreaterThan(0);
    expect(unionArea(placed, w, h) / (w * h)).toBeLessThanOrEqual(MAX_COVER_RATIO);
  });

  it("中央 60% 区域没有任何常驻元素，更没有常驻按钮", () => {
    const center = centerOf(w, h);
    expect(placed.filter((r) => intersects(r, center)).map((r) => r.id)).toEqual([]);
  });

  it("所有元素都在屏幕内", () => {
    for (const r of placed) {
      expect(r.left, r.id).toBeGreaterThanOrEqual(0);
      expect(r.top, r.id).toBeGreaterThanOrEqual(0);
      expect(r.right, r.id).toBeLessThanOrEqual(w);
      expect(r.bottom, r.id).toBeLessThanOrEqual(h);
    }
  });
});

describe("触控目标", () => {
  it("可点的元素都不小于 44×44", () => {
    const clickable = HUD_LAYOUT.filter((r) => r.interactive);
    expect(clickable.map((r) => r.id).sort()).toEqual(["net-banner", "settings", "target-cycle"]);
    for (const r of clickable) {
      expect(r.w, r.id).toBeGreaterThanOrEqual(TOUCH_MIN);
      expect(r.h, r.id).toBeGreaterThanOrEqual(TOUCH_MIN);
    }
  });

  it("临时的网络横幅在屏幕内，高度不小于 44（带重试按钮），不压住其他元素", () => {
    const all = placeRects(HUD_LAYOUT, 844);
    const banner = all.find((r) => r.id === "net-banner")!;
    expect(banner.left).toBeGreaterThanOrEqual(0);
    expect(banner.right).toBeLessThanOrEqual(844);
    expect(banner.bottom - banner.top).toBeGreaterThanOrEqual(TOUCH_MIN);
    for (const other of all.filter((r) => r.id !== "net-banner")) expect(intersects(banner, other), other.id).toBe(false);
  });

  it("元素之间不重叠", () => {
    const placed = placeRects(HUD_LAYOUT, 844);
    for (const a of placed) {
      for (const b of placed) {
        if (a.id < b.id) expect(intersects(a, b), `${a.id} × ${b.id}`).toBe(false);
      }
    }
  });
});
