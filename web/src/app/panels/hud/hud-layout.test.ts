import { describe, expect, it } from "vitest";
import { BOSS_LOW_CLEAR_PX, BOSS_ORNAMENT_PX, bossBarY, CENTER_FRACTION, HUD_EDGE, HUD_GAP_PX, HUD_LAYOUT, netBannerY, placeRects, rectById, STATUS_ICON_MAX_PX, STATUS_ROW_GAP_PX, TARGET_STATUS_ICON_MAX_PX, type PlacedRect } from "./hud-layout";

// 画面比例基准（2026-12-02 用户定照 mir3 原型，docs/architecture/world-projection.md“画面比例基准（mir3 对照）”）：
// HUD 是固定 CSS 像素（HUD 里 --u 固定为 1px），不随窗口缩放，窗口越大世界露出越多。布局测试按真实像素在
// 1920×1080 与 1280×720 两种窗口下量（另加 21:9 宽屏）：元素不重叠、不出屏、中央 60% 区域无常驻元素。
// DEC-2026-167 PC 布局（用户选定方案 C）：左上自身框、紧挨着的目标框，左侧任务追踪，右上圆形小地图，
// 底部居中双排 20 格技能栏坐在底座里、两侧月弧资源槽，贴底经验条，右下系统按钮，左下聊天框。
const VIEWPORTS = [
  { name: "1920×1080", w: 1920, h: 1080 },
  { name: "1280×720", w: 1280, h: 720 },
  { name: "2520×1080（21:9 宽屏）", w: 2520, h: 1080 },
] as const;

const ROW1 = ["skill-1", "skill-2", "skill-3", "skill-4", "skill-5", "skill-6", "skill-7", "skill-8", "skill-9", "skill-0"];
const ROW2 = ["skill-q", "skill-w", "skill-e", "skill-r", "skill-t", "skill-y", "skill-u", "skill-i", "skill-o", "skill-p"];
const GRID = [...ROW1, ...ROW2];
const SYSTEM = ["sys-character", "sys-bag", "sys-skills", "sys-quest", "sys-sect", "sys-friends", "sys-shop", "settings"];
const MAP_BUTTONS = ["map-zoom-in", "map-zoom-out", "map-world", "target-cycle", "recall"];

const MAX_COVER_RATIO = 0.35;
/** 1920×1080 下常态遮挡上限：固定像素后应远低于旧的等比缩放（旧布局 1920×1080 实测 32.7%，见 world-projection.md）。 */
const MAX_COVER_RATIO_1080 = 0.15;
/**
 * 最小可点区域 28×28 像素：PC 用鼠标点（DEC-2026-167 PC 布局；2026-12-01 用户定 PC 优先，手机触控 44 的下限随手机布局放到 P9）。
 * mir3 对照的最小按钮（菜单按钮 44×36）与小地图旁的圆按钮都不小于它。
 */
const TOUCH_MIN = 28;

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
  it("包含 PC 布局的全部区块；网络横幅、回城读条、拾取列表、取消区、交互按钮、首领条是临时元素；技能底座与系统按钮面板是底框", () => {
    expect(HUD_LAYOUT.map((r) => r.id).sort()).toEqual(
      [
        "self",
        "self-status",
        "safe-zone",
        "target",
        "target-status",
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
        "boss-bar",
        "recall-bar",
        "pickup-toasts",
        "interact",
        "loot-list",
        "skill-cancel",
      ].sort(),
    );
    expect(HUD_LAYOUT.filter((r) => r.transient === true).map((r) => r.id).sort()).toEqual(["boss-bar", "interact", "loot-list", "net-banner", "pickup-toasts", "recall-bar", "skill-cancel", "target-status"]);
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

describe("固定像素的两种约束", () => {
  const at = (w: number, h: number, id: string): PlacedRect => placeRects(HUD_LAYOUT, w, h).find((r) => r.id === id)!;

  it("技能底座在窄窗口里整体右推让开聊天框（dockPush），宽窗口里网格居中", () => {
    const mid = (w: number, h: number): number => (at(w, h, "skill-1").left + at(w, h, "skill-0").right) / 2;
    expect(mid(1920, 1080)).toBeCloseTo(960, 6);
    expect(at(1280, 720, "skill-dock").left).toBeGreaterThan(at(1280, 720, "chat").right);
    expect(mid(1280, 720)).toBeGreaterThan(640);
  });

  it("聊天框默认 160 高，窗口矮时高度收到中央区域下沿为止（capCenter）", () => {
    const chat = (w: number, h: number): PlacedRect => at(w, h, "chat");
    expect(chat(1920, 1080).bottom - chat(1920, 1080).top).toBe(160);
    expect(chat(1280, 720).top).toBeGreaterThanOrEqual(720 * 0.8);
  });
});

describe.each(VIEWPORTS)("PC 布局各区位置：$name", ({ w, h }) => {
  const all = placeRects(HUD_LAYOUT, w, h);
  const byId = (id: string): PlacedRect => all.find((r) => r.id === id)!;
  const size = (id: string): [number, number] => [byId(id).right - byId(id).left, byId(id).bottom - byId(id).top];

  it("自身框在左上角，约 280×78（mir3 对照）", () => {
    const self = byId("self");
    expect(self.left).toBe(HUD_EDGE);
    expect(self.top).toBe(HUD_EDGE);
    expect(size("self")).toEqual([280, 78]);
  });

  it("目标框宽约 340，紧挨在自身框右侧（同一高度带，间隙不超过 12），不比自身框高", () => {
    const self = byId("self");
    const target = byId("target");
    expect(size("target")[0]).toBe(340);
    expect(size("target")[1]).toBeLessThanOrEqual(size("self")[1]);
    expect(target.left).toBeGreaterThanOrEqual(self.right);
    expect(target.left - self.right).toBeLessThanOrEqual(12);
    expect(target.top).toBeLessThan(self.bottom);
  });

  it("小地图 140×140 在右上角，地图名在它上方，坐标行在它下方，延迟在右上角；地图按钮在小地图左侧一列", () => {
    const map = byId("minimap");
    expect(size("minimap")).toEqual([140, 140]);
    expect(w - map.right).toBe(HUD_EDGE);
    expect(map.top).toBeLessThanOrEqual(32);
    expect(byId("map-name").bottom).toBeLessThanOrEqual(map.top);
    expect(byId("map-info").top).toBeGreaterThanOrEqual(map.bottom);
    expect(byId("net").bottom).toBeLessThanOrEqual(map.top);
    expect(byId("net").right).toBe(map.right);
    for (const id of MAP_BUTTONS) {
      expect(byId(id).right, id).toBeLessThanOrEqual(map.left);
      expect(byId(id).left, id).toBe(byId(MAP_BUTTONS[0]!).left);
    }
  });

  it("技能栏两排各 10 格（格 46、间距 3，一排总宽 487）：第一排 1–0，第二排 Q–P，等大对齐", () => {
    const rows = [ROW1.map(byId), ROW2.map(byId)];
    for (const row of rows) {
      for (let i = 1; i < row.length; i += 1) {
        expect(row[i]!.top).toBe(row[0]!.top);
        expect(row[i]!.left - row[i - 1]!.right).toBeCloseTo(3, 6);
        expect(row[i]!.right - row[i]!.left).toBeCloseTo(46, 6);
      }
      expect(row[9]!.right - row[0]!.left).toBeCloseTo(487, 6);
    }
    expect(rows[1]![0]!.top - rows[0]![0]!.bottom).toBeCloseTo(3, 6);
    expect(rows[1]![0]!.left).toBe(rows[0]![0]!.left);
    expect(h - rows[1]![0]!.bottom).toBeLessThanOrEqual(24);
    expect(byId("skill-dock").left).toBeGreaterThan(byId("chat").right);
    expect(byId("skill-dock").right).toBeLessThan(byId("system-panel").left);
  });

  it("月弧在底座最外侧（左生命、右灵力），与两排技能格同高；普攻格在两排技能格最左边、与 1、Q 列留间隔，不与弧重叠", () => {
    const hp = byId("hp-arc");
    const mp = byId("mp-arc");
    const basic = byId("skill-basic");
    expect(hp.right).toBeLessThanOrEqual(basic.left);
    expect(byId("skill-1").left - basic.right).toBeGreaterThanOrEqual(4);
    expect(mp.left).toBeGreaterThanOrEqual(byId("skill-0").right);
    for (const arc of [hp, mp]) {
      expect(arc.right - arc.left).toBeGreaterThanOrEqual(36);
      expect(arc.bottom - arc.top).toBeCloseTo(byId("skill-q").bottom - byId("skill-1").top, 6);
    }
    const dock = byId("skill-dock");
    for (const id of ["hp-arc", "mp-arc", "skill-basic", ...GRID]) {
      const r = byId(id);
      expect(r.left >= dock.left && r.right <= dock.right && r.top >= dock.top && r.bottom <= dock.bottom, id).toBe(true);
    }
  });

  it("经验条是贴底横贯全宽的细条（高 14，装得下 11 号数字）", () => {
    const exp = byId("exp");
    expect(exp.left).toBe(0);
    expect(exp.right).toBe(w);
    expect(exp.bottom).toBe(h);
    expect(exp.bottom - exp.top).toBe(14);
    for (const r of all.filter((x) => x.id !== "exp")) expect(intersects(exp, r), r.id).toBe(false);
  });

  it("系统按钮 8 个（44×36，与 mir3 菜单按钮同大）两排各 4 个在右下角的面板里，设置在最右下", () => {
    const cells = SYSTEM.map(byId);
    for (const id of SYSTEM) expect(size(id), id).toEqual([44, 36]);
    for (const row of [cells.slice(0, 4), cells.slice(4)]) {
      for (let i = 1; i < row.length; i += 1) {
        expect(row[i]!.top).toBe(row[0]!.top);
        expect(row[i]!.left).toBeGreaterThanOrEqual(row[i - 1]!.right);
      }
    }
    expect(cells[4]!.top).toBeGreaterThanOrEqual(cells[0]!.bottom);
    expect(w - cells[7]!.right).toBe(HUD_EDGE);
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

  // 总指挥 2026-12-29（C14）：状态图标放大到 1920 下 26 像素，放不进自身框面板里那一排，改在自身框正下方、
  // 与任务追踪同宽，横排排满再换行，固定两行高；任务追踪往下让，不被压住。安全区标识留在自身框里。
  it("状态图标两行格在自身框下方、任务追踪上方，装得下两行最大图标；安全区标识仍在自身框里", () => {
    const self = byId("self");
    const buffs = byId("self-status");
    const quest = byId("quest-tracker");
    expect(buffs.top).toBeGreaterThanOrEqual(self.bottom);
    expect(buffs.bottom).toBeLessThanOrEqual(quest.top);
    expect(buffs.left).toBe(quest.left);
    expect(buffs.right - buffs.left).toBe(quest.right - quest.left);
    expect(buffs.bottom - buffs.top).toBeGreaterThanOrEqual(2 * STATUS_ICON_MAX_PX + STATUS_ROW_GAP_PX);
    const safe = byId("safe-zone");
    expect(safe.top).toBeGreaterThanOrEqual(self.top);
    expect(safe.bottom).toBeLessThanOrEqual(self.bottom);
    expect(safe.right).toBeLessThanOrEqual(self.right);
  });

  // 总指挥 2026-12-29：目标的状态图标比自身小一档（1920 下 22），在目标框正下方、与目标框同宽，最多两行；只在有目标时出现（临时格）。
  it("目标状态两行格在目标框正下方、同宽，装得下两行目标图标", () => {
    const target = byId("target");
    const st = byId("target-status");
    expect(st.top).toBeGreaterThanOrEqual(target.bottom);
    expect(st.top - target.bottom).toBeLessThanOrEqual(STATUS_ROW_GAP_PX);
    expect(st.left).toBe(target.left);
    expect(st.right).toBe(target.right);
    expect(st.bottom - st.top).toBeGreaterThanOrEqual(2 * TARGET_STATUS_ICON_MAX_PX + STATUS_ROW_GAP_PX);
  });

  it("聊天框 360 宽在左下角，在任务追踪下方", () => {
    const chat = byId("chat");
    expect(size("chat")[0]).toBe(360);
    expect(chat.left).toBe(HUD_EDGE);
    expect(h - chat.bottom).toBeLessThanOrEqual(24);
    expect(chat.top).toBeGreaterThanOrEqual(byId("quest-tracker").bottom);
    expect(chat.right).toBeLessThanOrEqual(byId("skill-dock").left);
  });

  it("任务追踪约 220 宽，在左侧、自身框下方，中央 60% 区域左边，高度装得下 3 条（每条不小于 28）", () => {
    const q = byId("quest-tracker");
    expect(size("quest-tracker")[0]).toBe(220);
    expect(q.left).toBe(HUD_EDGE);
    expect(q.top).toBeGreaterThanOrEqual(byId("self").bottom);
    expect(q.right).toBeLessThanOrEqual(w * 0.2);
    expect(q.bottom - q.top).toBeGreaterThanOrEqual(3 * TOUCH_MIN);
  });
});

describe.each(VIEWPORTS)("临时格：$name", ({ w, h }) => {
  const placed = placeRects(HUD_LAYOUT, w, h);
  const byId = (id: string): PlacedRect => placed.find((r) => r.id === id)!;

  it("回城读条（P2-C10，UI-HUD-007）在技能底座正上方，不压任何 HUD 元素（含临时元素），也不进中央 60% 区域", () => {
    const recall = byId("recall-bar");
    for (const other of placed.filter((r) => r.id !== "recall-bar")) expect(intersects(recall, other), other.id).toBe(false);
    expect(intersects(recall, centerOf(w, h))).toBe(false);
    expect(recall.bottom).toBeLessThanOrEqual(byId("skill-dock").top);
  });

  it("拾取列表（P2-C13，UI-HUD-004）在右下，不压任何 HUD 元素（含临时元素），不进中央 60% 区域，在屏幕内，装得下表头加四条", () => {
    const loot = byId("loot-list");
    for (const other of placed.filter((r) => r.id !== "loot-list")) expect(intersects(loot, other), other.id).toBe(false);
    expect(intersects(loot, centerOf(w, h))).toBe(false);
    expect(loot.left).toBeGreaterThan(w / 2);
    expect(loot.right).toBeLessThanOrEqual(w);
    expect(loot.bottom).toBeLessThanOrEqual(h);
    expect(loot.bottom - loot.top).toBeGreaterThanOrEqual(5 * TOUCH_MIN);
  });

  it("临时的网络横幅在屏幕内，高度不小于最小可点区域（带重试按钮），不压住其他元素", () => {
    const banner = byId("net-banner");
    expect(banner.left).toBeGreaterThanOrEqual(0);
    expect(banner.right).toBeLessThanOrEqual(w);
    expect(banner.bottom - banner.top).toBeGreaterThanOrEqual(TOUCH_MIN);
    for (const other of placed.filter((r) => r.id !== "net-banner")) expect(intersects(banner, other), other.id).toBe(false);
  });

  // 总指挥 2026-12-14：拾取提示在技能栏上方；回城读条贴着底座，提示在读条上方，两者同时出现也不互压。
  it("拾取提示在回城读条上方，水平居中于底座", () => {
    expect(byId("pickup-toasts").bottom).toBeLessThanOrEqual(byId("recall-bar").top);
    expect(byId("recall-bar").bottom).toBeLessThanOrEqual(byId("skill-dock").top);
  });

  it("取消区在技能底座上方", () => {
    expect(byId("skill-cancel").bottom).toBeLessThanOrEqual(byId("skill-dock").top);
  });
});

describe.each(VIEWPORTS)("HUD 布局测量：$name", ({ w, h }) => {
  // 临时元素（网络横幅等）只在特定状态出现，不算常驻。
  const placed = placeRects(
    HUD_LAYOUT.filter((r) => r.transient !== true),
    w,
    h,
  );

  // 实测（2026-12-02）：1920×1080 约 13.8%、1280×720 约 28.8%、2520×1080 约 10.8%，记在 world-projection.md 第 6 节。
  it("常态遮挡面积不超过屏幕的 35%（1920×1080 不超过 15%）", () => {
    const ratio = unionArea(placed, w, h) / (w * h);
    expect(ratio, `HUD 遮挡 ${w}×${h}: ${(ratio * 100).toFixed(1)}%`).toBeLessThanOrEqual(w === 1920 && h === 1080 ? MAX_COVER_RATIO_1080 : MAX_COVER_RATIO);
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

  it("元素之间不重叠（底框只和自己框住的元素重叠）", () => {
    const inside = (a: PlacedRect, b: PlacedRect): boolean => a.left >= b.left && a.right <= b.right && a.top >= b.top && a.bottom <= b.bottom;
    for (const a of placed) {
      for (const b of placed) {
        if (a.id >= b.id) continue;
        if (BACKDROPS.includes(b.id) && inside(a, b)) continue;
        if (BACKDROPS.includes(a.id) && inside(b, a)) continue;
        expect(intersects(a, b), `${a.id} × ${b.id}`).toBe(false);
      }
    }
  });
});

describe("点按目标", () => {
  it("可点的元素都不小于 28×28（PC 鼠标点按，DEC-2026-167）", () => {
    const clickable = HUD_LAYOUT.filter((r) => r.interactive);
    expect(clickable.map((r) => r.id).sort()).toEqual(
      ["chat", "interact", "loot-list", "net-banner", "quest-tracker", "skill-cancel", "skill-basic", ...GRID, ...SYSTEM, ...MAP_BUTTONS].sort(),
    );
    for (const r of clickable) {
      expect(r.w, r.id).toBeGreaterThanOrEqual(TOUCH_MIN);
      expect(r.h, r.id).toBeGreaterThanOrEqual(TOUCH_MIN);
    }
  });
});


describe("首领条位置（P2-C15）", () => {
  it.each([[1280, 720], [1707, 720], [1920, 1080], [2520, 1080]] as const)("%i×%i：不压目标框、小地图列和断线横幅", (w, h) => {
    const placed = placeRects(HUD_LAYOUT, w, h);
    const boss = placed.find((r) => r.id === "boss-bar")!;
    for (const id of ["self", "target", "map-zoom-in", "minimap", "net-banner"]) {
      const r = placed.find((p) => p.id === id);
      if (r === undefined) continue;
      const hit = boss.left < r.right && r.left < boss.right && boss.top < r.bottom && r.top < boss.bottom;
      expect(hit, `与 ${id} 重叠`).toBe(false);
    }
  });
});

// 总指挥 2026-12-29：首领条与目标框加状态格横向交叉时，首领条整体下移到这一块下沿以下、留一个间距（--sp-2）；不交叉时不动。
// 下移后不压施法预警（屏幕 30% 处）；断线横幅与世界提示跟着往下让。首领条两端的菱形饰算进横向范围。
describe("首领条避让目标状态格（总指挥 2026-12-29）", () => {
  const rects = new Map(HUD_LAYOUT.map((r) => [r.id, r] as const));
  const at = (id: string, w: number, h: number): PlacedRect => placeRects(HUD_LAYOUT, w, h).find((r) => r.id === id)!;
  const bossAt = (w: number, y: number) => {
    const b = rectById("boss-bar");
    const left = w / 2 - b.w / 2 - BOSS_ORNAMENT_PX;
    return { left, right: left + b.w + 2 * BOSS_ORNAMENT_PX, top: y, bottom: y + b.h };
  };

  it("1280 有目标：下移到目标状态格下沿加 8，不与目标框、状态格重叠", () => {
    const y = bossBarY(1280, rects, true);
    expect(y).toBe(at("target-status", 1280, 720).bottom + HUD_GAP_PX);
    const boss = bossAt(1280, y);
    for (const id of ["target", "target-status"]) {
      const r = at(id, 1280, 720);
      expect(boss.left < r.right && r.left < boss.right && boss.top < r.bottom && r.top < boss.bottom, id).toBe(false);
    }
  });

  it("1920 与 21:9 有目标：横向不交叉，位置不变；没有目标时任何宽度都不变", () => {
    expect(bossBarY(1920, rects, true)).toBe(rectById("boss-bar").y);
    expect(bossBarY(2520, rects, true)).toBe(rectById("boss-bar").y);
    expect(bossBarY(1280, rects, false)).toBe(rectById("boss-bar").y);
    expect(bossAt(1920, 0).left).toBeGreaterThanOrEqual(at("target-status", 1920, 1080).right);
  });

  it("下移后在 1280×720 下不压施法预警（top 30%），下沿与 tokens 的 --hud-boss-clear 一致", () => {
    const bottom = bossBarY(1280, rects, true) + rectById("boss-bar").h;
    expect(bottom).toBeLessThanOrEqual(720 * 0.3);
    expect(BOSS_LOW_CLEAR_PX).toBe(bottom + HUD_GAP_PX);
  });

  it("断线横幅：首领条不动时在原位；下移时让到首领条下沿加 8", () => {
    expect(netBannerY(rectById("boss-bar").y)).toBe(rectById("net-banner").y);
    const low = bossBarY(1280, rects, true);
    expect(netBannerY(low)).toBe(low + rectById("boss-bar").h + HUD_GAP_PX);
  });
});
