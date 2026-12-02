import { describe, expect, it } from "vitest";
import { HUD_LAYOUT, placeRects, type PlacedRect } from "./hud-layout";

// PC 优先（P1-C18）：HUD 的设计视口是 1280×720 设计单位，按窗口等比缩放（1920×1080 时 1 单位 = 1.5 像素）；
// 更宽的窗口（21:9）按高度缩放，横向多出来的设计单位留在两侧。手机布局放到 P9。
const VIEWPORTS = [
  { name: "1280×720（PC 1920×1080 同）", w: 1280, h: 720 },
  { name: "1707×720（21:9 宽屏）", w: 1707, h: 720 },
] as const;

const HOTBAR = ["skill-basic", "skill-1", "skill-2", "skill-3", "skill-4", "skill-5", "skill-6", "skill-7", "skill-8"];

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
      ["loot-list", "minimap", "net", "net-banner", "quest-tracker", "recall", "recall-bar", "system-menu", "safe-zone", "self", "self-status", "settings", "skill-cancel", "target", "target-cycle", ...HOTBAR].sort(),
    );
    expect(HUD_LAYOUT.filter((r) => r.transient === true).map((r) => r.id).sort()).toEqual(["loot-list", "net-banner", "recall-bar", "skill-cancel"]);
  });

  it("placeRects 把锚点偏移换算成绝对矩形", () => {
    const placed = placeRects(
      [
        { id: "a", anchor: "top-left", x: 10, y: 20, w: 30, h: 40, interactive: false },
        { id: "b", anchor: "top-right", x: 5, y: 6, w: 50, h: 60, interactive: false },
        { id: "c", anchor: "top-center", x: -10, y: 2, w: 100, h: 10, interactive: true },
        { id: "d", anchor: "bottom-right", x: 7, y: 8, w: 20, h: 30, interactive: true },
        { id: "e", anchor: "bottom-center", x: 10, y: 8, w: 20, h: 30, interactive: true },
      ],
      800,
      400,
    );
    expect(placed).toEqual([
      { id: "a", left: 10, top: 20, right: 40, bottom: 60, interactive: false },
      { id: "b", left: 745, top: 6, right: 795, bottom: 66, interactive: false },
      { id: "c", left: 340, top: 2, right: 440, bottom: 12, interactive: true },
      { id: "d", left: 773, top: 362, right: 793, bottom: 392, interactive: true },
      { id: "e", left: 400, top: 362, right: 420, bottom: 392, interactive: true },
    ]);
  });
});

describe("回城读条格（P2-C10，UI-HUD-007）", () => {
  it("在技能栏正上方，不压任何 HUD 元素（包括断线横幅与拖拽取消区这类临时元素），也不进中央 60% 区域", () => {
    const placed = placeRects(HUD_LAYOUT, 1280, 720);
    const recall = placed.find((r) => r.id === "recall-bar") as PlacedRect;
    for (const other of placed.filter((r) => r.id !== "recall-bar")) expect(intersects(recall, other), other.id).toBe(false);
    expect(intersects(recall, centerOf(1280, 720))).toBe(false);
    const bar = placed.find((r) => r.id === "skill-basic") as PlacedRect;
    expect(recall.bottom).toBeLessThanOrEqual(bar.top);
  });
});

describe("拾取列表格（P2-C13，UI-HUD-004）", () => {
  it.each(VIEWPORTS)("$name：在右下，不压任何 HUD 元素（含临时元素），不进中央 60% 区域，在屏幕内", ({ w, h }) => {
    const placed = placeRects(HUD_LAYOUT, w, h);
    const loot = placed.find((r) => r.id === "loot-list") as PlacedRect;
    for (const other of placed.filter((r) => r.id !== "loot-list")) expect(intersects(loot, other), other.id).toBe(false);
    expect(intersects(loot, centerOf(w, h))).toBe(false);
    expect(loot.left).toBeGreaterThanOrEqual(0);
    expect(loot.right).toBeLessThanOrEqual(w);
    expect(loot.bottom).toBeLessThanOrEqual(h);
    expect(loot.left).toBeGreaterThan(w / 2);
  });

  it("装得下表头加至少四条（每条不低于 44）", () => {
    const loot = placeRects(HUD_LAYOUT, 1280, 720).find((r) => r.id === "loot-list") as PlacedRect;
    expect(loot.bottom - loot.top).toBeGreaterThanOrEqual(5 * TOUCH_MIN);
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

describe("PC 技能栏与点按目标", () => {
  const all = placeRects(HUD_LAYOUT, 1280, 720);
  const byId = (id: string): PlacedRect => all.find((r) => r.id === id)!;

  it("可点的元素都不小于 44×44（鼠标点按）", () => {
    const clickable = HUD_LAYOUT.filter((r) => r.interactive);
    expect(clickable.map((r) => r.id).sort()).toEqual(["loot-list", "net-banner", "quest-tracker", "recall", "settings", "skill-cancel", "system-menu", "target-cycle", ...HOTBAR].sort());
    for (const r of clickable) {
      expect(r.w, r.id).toBeGreaterThanOrEqual(TOUCH_MIN);
      expect(r.h, r.id).toBeGreaterThanOrEqual(TOUCH_MIN);
    }
  });

  it("技能栏在底部居中横排：普攻在最左，1–8 号依次向右，等大、同一行", () => {
    const keys = HOTBAR.map(byId);
    const top = keys[0]!.top;
    for (let i = 1; i < keys.length; i += 1) {
      expect(keys[i]!.top, HOTBAR[i]).toBe(top);
      expect(keys[i]!.left, HOTBAR[i]).toBeGreaterThan(keys[i - 1]!.right);
    }
    expect(720 - keys[0]!.bottom).toBeLessThanOrEqual(24);
    const mid = (keys[0]!.left + keys[keys.length - 1]!.right) / 2;
    expect(Math.abs(mid - 640)).toBeLessThanOrEqual(2);
  });

  it("任务追踪在左侧中部（04_ux/02 §5.1）：在自身状态列下方、中央 60% 区域左边，高度装得下 3 条（每条不小于 44）", () => {
    const q = byId("quest-tracker");
    expect(q.left).toBeLessThanOrEqual(24);
    expect(q.top).toBeGreaterThanOrEqual(byId("safe-zone").bottom);
    expect(q.right).toBeLessThanOrEqual(1280 * 0.2);
    expect(q.top).toBeLessThan(360);
    expect(q.bottom).toBeGreaterThan(360);
    expect(q.bottom - q.top).toBeGreaterThanOrEqual(3 * TOUCH_MIN);
  });

  it("小地图在 PC 上更大（不小于 180×180）", () => {
    const m = byId("minimap");
    expect(m.right - m.left).toBeGreaterThanOrEqual(180);
    expect(m.bottom - m.top).toBeGreaterThanOrEqual(180);
  });

  it("临时的网络横幅在屏幕内，高度不小于 44（带重试按钮），不压住其他元素", () => {
    const banner = byId("net-banner");
    expect(banner.left).toBeGreaterThanOrEqual(0);
    expect(banner.right).toBeLessThanOrEqual(1280);
    expect(banner.bottom - banner.top).toBeGreaterThanOrEqual(TOUCH_MIN);
    for (const other of all.filter((r) => r.id !== "net-banner")) expect(intersects(banner, other), other.id).toBe(false);
  });

  it("取消区在技能栏上方，且不与任何技能键重叠", () => {
    const cancel = byId("skill-cancel");
    for (const id of HOTBAR) expect(cancel.bottom, id).toBeLessThanOrEqual(byId(id).top);
  });

  it("元素之间不重叠", () => {
    for (const a of all) {
      for (const b of all) {
        if (a.id < b.id) expect(intersects(a, b), `${a.id} × ${b.id}`).toBe(false);
      }
    }
  });
});
