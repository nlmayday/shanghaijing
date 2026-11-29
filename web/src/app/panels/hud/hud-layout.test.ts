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
  it("包含自身状态、目标框、目标切换、安全区标识、小地图、网络、设置与技能区；网络横幅和取消区是临时元素", () => {
    expect(HUD_LAYOUT.map((r) => r.id).sort()).toEqual(
      ["minimap", "net", "net-banner", "safe-zone", "self", "self-status", "settings", "skill-basic", "skill-cancel", "skill-1", "skill-2", "skill-3", "target", "target-cycle"].sort(),
    );
    expect(HUD_LAYOUT.filter((r) => r.transient === true).map((r) => r.id).sort()).toEqual(["net-banner", "skill-cancel"]);
  });

  it("placeRects 把锚点偏移换算成绝对矩形", () => {
    const placed = placeRects(
      [
        { id: "a", anchor: "top-left", x: 10, y: 20, w: 30, h: 40, interactive: false },
        { id: "b", anchor: "top-right", x: 5, y: 6, w: 50, h: 60, interactive: false },
        { id: "c", anchor: "top-center", x: -10, y: 2, w: 100, h: 10, interactive: true },
        { id: "d", anchor: "bottom-right", x: 7, y: 8, w: 20, h: 30, interactive: true },
      ],
      800,
      400,
    );
    expect(placed).toEqual([
      { id: "a", left: 10, top: 20, right: 40, bottom: 60, interactive: false },
      { id: "b", left: 745, top: 6, right: 795, bottom: 66, interactive: false },
      { id: "c", left: 340, top: 2, right: 440, bottom: 12, interactive: true },
      { id: "d", left: 773, top: 362, right: 793, bottom: 392, interactive: true },
    ]);
  });
});

describe.each(VIEWPORTS)("HUD 布局测量：$name", ({ w, h }) => {
  // 临时元素（网络横幅）只在断线时出现，不算常驻。
  const placed = placeRects(
    HUD_LAYOUT.filter((r) => r.transient !== true),
    w,
    h,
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
    expect(clickable.map((r) => r.id).sort()).toEqual(["net-banner", "settings", "skill-basic", "skill-cancel", "skill-1", "skill-2", "skill-3", "target-cycle"].sort());
    for (const r of clickable) {
      expect(r.w, r.id).toBeGreaterThanOrEqual(TOUCH_MIN);
      expect(r.h, r.id).toBeGreaterThanOrEqual(TOUCH_MIN);
    }
  });

  it("临时的网络横幅在屏幕内，高度不小于 44（带重试按钮），不压住其他元素", () => {
    const all = placeRects(HUD_LAYOUT, 844, 390);
    const banner = all.find((r) => r.id === "net-banner")!;
    expect(banner.left).toBeGreaterThanOrEqual(0);
    expect(banner.right).toBeLessThanOrEqual(844);
    expect(banner.bottom - banner.top).toBeGreaterThanOrEqual(TOUCH_MIN);
    for (const other of all.filter((r) => r.id !== "net-banner")) expect(intersects(banner, other), other.id).toBe(false);
  });

  it("关键战斗键（技能键）不小于 56×56，取消区不小于 56×56（04_ux/02 §9）", () => {
    for (const id of ["skill-basic", "skill-1", "skill-2", "skill-3", "skill-cancel"]) {
      const r = HUD_LAYOUT.find((x) => x.id === id)!;
      expect(r.w, id).toBeGreaterThanOrEqual(56);
      expect(r.h, id).toBeGreaterThanOrEqual(56);
    }
  });

  it("取消区在技能区上方，且不与任何技能键重叠", () => {
    const all = placeRects(HUD_LAYOUT, 844, 390);
    const cancel = all.find((r) => r.id === "skill-cancel")!;
    for (const k of all.filter((r) => r.id.startsWith("skill-") && r.id !== "skill-cancel")) {
      expect(cancel.bottom, k.id).toBeLessThanOrEqual(k.top);
    }
  });

  it("元素之间不重叠", () => {
    const placed = placeRects(HUD_LAYOUT, 844, 390);
    for (const a of placed) {
      for (const b of placed) {
        if (a.id < b.id) expect(intersects(a, b), `${a.id} × ${b.id}`).toBe(false);
      }
    }
  });
});
