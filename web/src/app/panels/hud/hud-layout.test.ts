import { describe, expect, it } from "vitest";
import { HUD_LAYOUT, placeRects, type PlacedRect } from "./hud-layout";

// PC 优先（P1-C18）：HUD 的设计视口是 1280×720 设计单位，按窗口等比缩放（1920×1080 时 1 单位 = 1.5 像素）；
// 更宽的窗口（21:9）按高度缩放，横向多出来的设计单位留在两侧。手机布局放到 P9。
// DEC-2026-167 PC 布局（用户选定方案 C）：左上自身框、紧挨着的目标框，左侧任务追踪，右上圆形小地图，
// 底部居中双排 20 格技能栏坐在底座里、两侧月弧资源槽，贴底经验条，右下系统按钮，左下聊天框。
const VIEWPORTS = [
  { name: "1280×720（PC 1920×1080 同）", w: 1280, h: 720 },
  { name: "1707×720（21:9 宽屏）", w: 1707, h: 720 },
] as const;

const ROW1 = ["skill-1", "skill-2", "skill-3", "skill-4", "skill-5", "skill-6", "skill-7", "skill-8", "skill-9", "skill-0"];
const ROW2 = ["skill-q", "skill-w", "skill-e", "skill-r", "skill-t", "skill-y", "skill-u", "skill-i", "skill-o", "skill-p"];
const GRID = [...ROW1, ...ROW2];
const SYSTEM = ["sys-character", "sys-bag", "sys-skills", "sys-quest", "sys-sect", "sys-friends", "sys-shop", "settings"];
const MAP_BUTTONS = ["map-zoom-in", "map-zoom-out", "map-world", "recall"];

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

const BACKDROPS = HUD_LAYOUT.filter((r) => r.backdrop === true).map((r) => r.id);

describe("布局规格", () => {
  it("包含 PC 布局的全部区块；网络横幅、回城读条、拾取列表、取消区是临时元素；技能底座与系统按钮面板是底框", () => {
    expect(HUD_LAYOUT.map((r) => r.id).sort()).toEqual(
      [
        "self",
        "self-status",
        "safe-zone",
        "target",
        "target-cycle",
        "quest-tracker",
        "map-name",
        "minimap",
        "map-info",
        "net",
        ...MAP_BUTTONS,
        "chat",
        "exp",
        "skill-dock",
        "hp-arc",
        "mp-arc",
        "skill-basic",
        ...GRID,
        "system-panel",
        ...SYSTEM,
        "net-banner",
        "recall-bar",
        "loot-list",
        "skill-cancel",
      ].sort(),
    );
    expect(HUD_LAYOUT.filter((r) => r.transient === true).map((r) => r.id).sort()).toEqual(["loot-list", "net-banner", "recall-bar", "skill-cancel"]);
    expect([...BACKDROPS].sort()).toEqual(["self", "skill-dock", "system-panel"]);
  });

  it("placeRects 把锚点偏移换算成绝对矩形（含左下与贴底横贯）", () => {
    const placed = placeRects(
      [
        { id: "a", anchor: "top-left", x: 10, y: 20, w: 30, h: 40, interactive: false },
        { id: "b", anchor: "top-right", x: 5, y: 6, w: 50, h: 60, interactive: false },
        { id: "c", anchor: "top-center", x: -10, y: 2, w: 100, h: 10, interactive: true },
        { id: "d", anchor: "bottom-right", x: 7, y: 8, w: 20, h: 30, interactive: true },
        { id: "e", anchor: "bottom-center", x: 10, y: 8, w: 20, h: 30, interactive: true },
        { id: "f", anchor: "bottom-left", x: 7, y: 8, w: 20, h: 30, interactive: true },
        { id: "g", anchor: "bottom-stretch", x: 4, y: 2, w: 0, h: 10, interactive: false },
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
      { id: "f", left: 7, top: 362, right: 27, bottom: 392, interactive: true },
      { id: "g", left: 4, top: 388, right: 796, bottom: 398, interactive: false },
    ]);
  });
});

describe.each(VIEWPORTS)("PC 布局各区位置：$name", ({ w, h }) => {
  const all = placeRects(HUD_LAYOUT, w, h);
  const byId = (id: string): PlacedRect => all.find((r) => r.id === id)!;

  it("自身框在左上角", () => {
    const self = byId("self");
    expect(self.left).toBeLessThanOrEqual(16);
    expect(self.top).toBeLessThanOrEqual(16);
  });

  it("目标框紧挨在自身框右侧（同一高度带，间隙不超过 16）", () => {
    const self = byId("self");
    const target = byId("target");
    expect(target.left).toBeGreaterThanOrEqual(self.right);
    expect(target.left - self.right).toBeLessThanOrEqual(16);
    expect(target.top).toBeLessThan(self.bottom);
    expect(byId("target-cycle").left).toBeGreaterThanOrEqual(target.right);
  });

  it("小地图在右上角，地图名在它上方，坐标行在它下方，延迟在右上角；地图按钮在小地图左侧一列", () => {
    const map = byId("minimap");
    expect(w - map.right).toBeLessThanOrEqual(16);
    expect(map.top).toBeLessThanOrEqual(40);
    expect(byId("map-name").bottom).toBeLessThanOrEqual(map.top);
    expect(byId("map-info").top).toBeGreaterThanOrEqual(map.bottom);
    expect(byId("net").bottom).toBeLessThanOrEqual(map.top);
    expect(byId("net").right).toBe(map.right);
    for (const id of MAP_BUTTONS) {
      expect(byId(id).right, id).toBeLessThanOrEqual(map.left);
      expect(byId(id).left, id).toBe(byId(MAP_BUTTONS[0]!).left);
    }
  });

  it("技能栏两排各 10 格，底部居中：第一排 1–0，第二排 Q–P，等大对齐", () => {
    const rows = [ROW1.map(byId), ROW2.map(byId)];
    for (const row of rows) {
      for (let i = 1; i < row.length; i += 1) {
        expect(row[i]!.top).toBe(row[0]!.top);
        expect(row[i]!.left).toBeGreaterThan(row[i - 1]!.right - 1);
        expect(row[i]!.right - row[i]!.left).toBe(row[0]!.right - row[0]!.left);
      }
    }
    expect(rows[0]![0]!.bottom).toBeLessThanOrEqual(rows[1]![0]!.top);
    expect(rows[1]![0]!.left).toBe(rows[0]![0]!.left);
    // 方案 C 的底座略偏左（左侧多一个普攻格）：网格中线离屏幕中线不超过 48，底座夹在聊天框与系统按钮面板之间。
    const mid = (rows[0]![0]!.left + rows[0]![9]!.right) / 2;
    expect(Math.abs(mid - w / 2)).toBeLessThanOrEqual(48);
    expect(h - rows[1]![0]!.bottom).toBeLessThanOrEqual(32);
    expect(byId("skill-dock").left).toBeGreaterThan(byId("chat").right);
    expect(byId("skill-dock").right).toBeLessThan(byId("system-panel").left);
  });

  it("月弧在底座最外侧（左生命、右灵力），宽度装得下“当前/上限”一行；普攻格在两排技能格最左边、与 1、Q 列留间隔，不与弧重叠", () => {
    const first = byId("skill-1");
    const last = byId("skill-0");
    const hp = byId("hp-arc");
    const mp = byId("mp-arc");
    const basic = byId("skill-basic");
    expect(hp.right).toBeLessThanOrEqual(basic.left);
    expect(first.left - basic.right).toBeGreaterThanOrEqual(4);
    expect(mp.left).toBeGreaterThanOrEqual(last.right);
    // 数值两行竖排、按位数缩字号，弧槽宽 42 装得下五位数。
    for (const arc of [hp, mp]) expect(arc.right - arc.left).toBeGreaterThanOrEqual(42);
    const dock = byId("skill-dock");
    for (const id of ["hp-arc", "mp-arc", "skill-basic", ...GRID]) {
      const r = byId(id);
      expect(r.left >= dock.left && r.right <= dock.right && r.top >= dock.top && r.bottom <= dock.bottom, id).toBe(true);
    }
  });

  it("经验条贴底、横贯全宽，高度装得下 14 号字（不被屏幕底边切掉）", () => {
    const exp = byId("exp");
    expect(exp.left).toBe(0);
    expect(exp.right).toBe(w);
    expect(exp.bottom).toBe(h);
    expect(exp.bottom - exp.top).toBeGreaterThanOrEqual(18);
    for (const r of all.filter((x) => x.id !== "exp")) expect(intersects(exp, r), r.id).toBe(false);
  });

  it("系统按钮 8 个一排在右下角的面板里，设置在最右", () => {
    const cells = SYSTEM.map(byId);
    for (let i = 1; i < cells.length; i += 1) {
      expect(cells[i]!.top).toBe(cells[0]!.top);
      expect(cells[i]!.left).toBeGreaterThanOrEqual(cells[i - 1]!.right);
    }
    expect(w - cells[7]!.right).toBeLessThanOrEqual(16);
    expect(cells[0]!.left).toBeGreaterThan(w / 2);
    const panel = byId("system-panel");
    for (const c of cells) expect(c.left >= panel.left && c.right <= panel.right && c.top >= panel.top && c.bottom <= panel.bottom).toBe(true);
    expect(h - panel.bottom).toBeLessThanOrEqual(24);
  });

  it("底部一排对齐：聊天框、技能底座、系统按钮面板底边对齐，都坐在经验条之上、留同样的间距", () => {
    const bottoms = ["chat", "skill-dock", "system-panel"].map((id) => byId(id).bottom);
    expect(new Set(bottoms).size).toBe(1);
    const gap = byId("exp").top - bottoms[0]!;
    expect(gap).toBeGreaterThanOrEqual(2);
    expect(gap).toBeLessThanOrEqual(8);
  });

  it("增益图标一排固定高度、在自身框面板里（条下方），安全区标识在同一排右侧", () => {
    const self = byId("self");
    const buffs = byId("self-status");
    expect(buffs.top).toBeGreaterThanOrEqual(self.top);
    expect(buffs.bottom).toBeLessThanOrEqual(self.bottom);
    // 增益图标约 28 像素（1920 宽，约 19 单位），一排的高度装得下图标与上下留白。
    expect(buffs.bottom - buffs.top).toBeGreaterThanOrEqual(24);
    const safe = byId("safe-zone");
    expect(safe.top).toBe(buffs.top);
    expect(safe.left).toBeGreaterThanOrEqual(buffs.right);
  });

  it("方案 C 第三轮比例（以 1920 宽量，1 单位 = 1.5 像素）：自身框装得下直径 100 的头像（约 150 像素），聊天框约 290×120 以上（约 440×180 像素，高度受中央区域限制），系统按钮 44×44（约 64 像素）", () => {
    const self = byId("self");
    expect(self.bottom - self.top).toBeGreaterThanOrEqual(104);
    expect(self.right - self.left).toBeGreaterThanOrEqual(320);
    const chat = byId("chat");
    expect(chat.right - chat.left).toBeGreaterThanOrEqual(288);
    expect(chat.bottom - chat.top).toBeGreaterThanOrEqual(120);
    for (const id of SYSTEM) {
      expect(byId(id).right - byId(id).left, id).toBe(44);
      expect(byId(id).bottom - byId(id).top, id).toBe(44);
    }
  });

  it("目标框是紧凑样式（高不超过 64）", () => {
    const t = byId("target");
    expect(t.bottom - t.top).toBeLessThanOrEqual(64);
  });

  it("聊天框在左下角，在任务追踪下方", () => {
    const chat = byId("chat");
    expect(chat.left).toBeLessThanOrEqual(16);
    expect(h - chat.bottom).toBeLessThanOrEqual(24);
    expect(chat.top).toBeGreaterThanOrEqual(byId("quest-tracker").bottom);
    expect(chat.right).toBeLessThanOrEqual(byId("skill-dock").left);
  });
});

describe("回城读条格（P2-C10，UI-HUD-007）", () => {
  it("在技能底座正上方，不压任何 HUD 元素（包括断线横幅与拖拽取消区这类临时元素），也不进中央 60% 区域", () => {
    const placed = placeRects(HUD_LAYOUT, 1280, 720);
    const recall = placed.find((r) => r.id === "recall-bar") as PlacedRect;
    for (const other of placed.filter((r) => r.id !== "recall-bar")) expect(intersects(recall, other), other.id).toBe(false);
    expect(intersects(recall, centerOf(1280, 720))).toBe(false);
    const dock = placed.find((r) => r.id === "skill-dock") as PlacedRect;
    expect(recall.bottom).toBeLessThanOrEqual(dock.top);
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

describe("点按目标与重叠", () => {
  const all = placeRects(HUD_LAYOUT, 1280, 720);
  const byId = (id: string): PlacedRect => all.find((r) => r.id === id)!;

  it("可点的元素都不小于 44×44（鼠标点按）", () => {
    const clickable = HUD_LAYOUT.filter((r) => r.interactive);
    expect(clickable.map((r) => r.id).sort()).toEqual(
      ["chat", "loot-list", "net-banner", "quest-tracker", "skill-cancel", "target-cycle", "skill-basic", ...GRID, ...SYSTEM, ...MAP_BUTTONS].sort(),
    );
    for (const r of clickable) {
      expect(r.w, r.id).toBeGreaterThanOrEqual(TOUCH_MIN);
      expect(r.h, r.id).toBeGreaterThanOrEqual(TOUCH_MIN);
    }
  });

  it("任务追踪在左侧中部（04_ux/02 §5.1）：在自身框与安全区标识下方、中央 60% 区域左边，高度装得下 3 条（每条不小于 44）", () => {
    const q = byId("quest-tracker");
    expect(q.left).toBeLessThanOrEqual(24);
    expect(q.top).toBeGreaterThanOrEqual(byId("safe-zone").bottom);
    expect(q.right).toBeLessThanOrEqual(1280 * 0.2);
    expect(q.top).toBeLessThan(360);
    expect(q.bottom).toBeGreaterThan(360);
    expect(q.bottom - q.top).toBeGreaterThanOrEqual(3 * TOUCH_MIN);
  });

  it("小地图在 PC 上不小于 180×180", () => {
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

  it("取消区在技能底座上方", () => {
    expect(byId("skill-cancel").bottom).toBeLessThanOrEqual(byId("skill-dock").top);
  });

  it("元素之间不重叠（底框只和自己框住的元素重叠）", () => {
    const inside = (a: PlacedRect, b: PlacedRect): boolean => a.left >= b.left && a.right <= b.right && a.top >= b.top && a.bottom <= b.bottom;
    for (const a of all) {
      for (const b of all) {
        if (a.id >= b.id) continue;
        if (BACKDROPS.includes(b.id) && inside(a, b)) continue;
        if (BACKDROPS.includes(a.id) && inside(b, a)) continue;
        expect(intersects(a, b), `${a.id} × ${b.id}`).toBe(false);
      }
    }
  });
});
