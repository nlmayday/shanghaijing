import { describe, expect, it } from "vitest";
import { HUD_LAYOUT, placeRects } from "./hud/hud-layout";
import { DOCK, DOCK_GAP } from "./dock/dock-size";
import { defaultWindowRect, skillBarTop, windowHeight, windowOrigin, windowScale, WINDOW_IDS, WINDOW_MAY_COVER, WINDOW_SIZE, type DesignRect } from "./window-layout";

const overlaps = (a: DesignRect, b: { left: number; top: number; right: number; bottom: number }): boolean =>
  a.x < b.right && a.x + a.w > b.left && a.y < b.bottom && a.y + a.h > b.top;

// 窗口式面板与 HUD 一样是固定 CSS 像素（画面比例基准，mir3 对照）：默认落点按真实窗口大小算，1920×1080 与 1280×720 都要避开 HUD。
const VIEWS = [
  { name: "1920×1080", width: 1920, height: 1080 },
  { name: "1280×720", width: 1280, height: 720 },
] as const;

describe("固定像素：落点按真实窗口算", () => {
  it("渲染高度取 min(规格高度, 顶线到技能栏上方的空间)（总指挥 2026-12-28：1280 下背包、仓库、商店不压技能栏）", () => {
    for (const id of ["bag", "warehouse", "shop"] as const) {
      expect(windowHeight(id, { width: 1920, height: 1080 })).toBe(WINDOW_SIZE[id].h);
      const small = { width: 1280, height: 720 };
      const r = defaultWindowRect(id, small);
      // 高度按设计单位给窗口（窗口整体按 windowScale 缩放，巡检 2026-12-29）。
      expect(windowHeight(id, small)).toBe(Math.floor(r.h / windowScale(small)));
      expect(windowHeight(id, small)).toBeLessThanOrEqual(WINDOW_SIZE[id].h);
    }
    // 仓库、商店与停靠背包同高，规格高度就是实际渲染的 DOCK.h。
    expect(WINDOW_SIZE.warehouse.h).toBe(DOCK.h);
    expect(WINDOW_SIZE.shop.h).toBe(DOCK.h);
  });

  it("落点用的背包宽度就是背包实际渲染的宽度（DOCK.bagW，10 列）：两者不一致时背包会向右盖住小地图（总指挥 2026-12-28 实机截图）", () => {
    expect(WINDOW_SIZE.bag.w).toBe(DOCK.bagW);
    // 仓库、商店居中的是“窗口 + 停靠背包”这一对：宽度同样按实际渲染算。
    expect(WINDOW_SIZE.warehouse.w).toBe(DOCK.warehouseW + DOCK_GAP + DOCK.bagW);
    expect(WINDOW_SIZE.shop.w).toBe(DOCK.shopW + DOCK_GAP + DOCK.bagW);
  });

  it("居中的窗口在 1920 宽里仍居中，背包贴着小地图左侧按钮列的左边（隔一个窗口间距）；windowOrigin 取整", () => {
    const view = { width: 1920, height: 1080 };
    const map = defaultWindowRect("map", view);
    expect(map.x + map.w / 2).toBe(960);
    const column = placeRects(HUD_LAYOUT, 1920, 1080).find((h) => h.id === "map-zoom-in");
    const bag = defaultWindowRect("bag", view);
    expect(bag.x + bag.w).toBeLessThanOrEqual(column?.left ?? 0);
    expect(column!.left - (bag.x + bag.w)).toBeLessThanOrEqual(16);
    expect(windowOrigin("map", view)).toEqual({ x: Math.round(map.x), y: Math.round(map.y) });
  });
});

describe.each(VIEWS)("系统窗口的默认落点（$name，固定像素）", (VIEW) => {
  const HUD_DESIGN = VIEW;
  const defaultWindowRectAt = (id: Parameters<typeof defaultWindowRect>[0]): DesignRect => defaultWindowRect(id, VIEW);
  const hud = placeRects(
    HUD_LAYOUT.filter((r) => r.transient !== true),
    HUD_DESIGN.width,
    HUD_DESIGN.height,
  );

  for (const id of WINDOW_IDS) {
    it(`${id}：整块在视口内，不压任何常驻 HUD 元素（自身状态及其下方的状态图标、目标框、小地图、技能栏、任务追踪；登记的例外除外）`, () => {
      const r = defaultWindowRectAt(id);
      expect(r.x).toBeGreaterThanOrEqual(0);
      expect(r.y).toBeGreaterThanOrEqual(0);
      expect(r.x + r.w).toBeLessThanOrEqual(HUD_DESIGN.width);
      expect(r.y + r.h).toBeLessThanOrEqual(HUD_DESIGN.height);
      const allowed = WINDOW_MAY_COVER[id] ?? [];
      for (const h of hud.filter((x) => !allowed.includes(x.id))) expect(overlaps(r, h), `${id} 压住了 ${h.id}`).toBe(false);
    });
  }

  it("允许盖住的：角色页（角色、境界与功法）盖左侧的任务追踪与聊天框；背包盖小地图左侧的按钮列；居中的大窗口盖聊天框右上角（DEC-2026-167，1280 宽放不下）", () => {
    expect(WINDOW_MAY_COVER).toEqual({
      character: ["quest-tracker", "self-status"],
      bag: ["map-zoom-in", "map-zoom-out", "map-world", "recall", "target-cycle"],
      warehouse: ["quest-tracker", "self-status", "map-zoom-in", "map-zoom-out", "map-world", "recall", "target-cycle"],
      shop: ["quest-tracker", "self-status", "map-zoom-in", "map-zoom-out", "map-world", "recall", "target-cycle"],
      map: ["chat", "quest-tracker", "self-status", "map-zoom-in", "map-zoom-out", "map-world", "recall", "target-cycle"],
    });
  });

  it("任务窗口在任务追踪右边、自身状态列右边，不盖住追踪（WINDOW_IDS 含 quest，上面的逐个检查覆盖它）", () => {
    expect(WINDOW_IDS).toContain("quest");
    const r = defaultWindowRectAt("quest");
    const tracker = hud.find((h) => h.id === "quest-tracker");
    expect(r.x).toBeGreaterThanOrEqual(tracker?.right ?? Number.POSITIVE_INFINITY);
  });

  // 总指挥 2026-12-02：背包放在小地图与按钮列的左边、目标框下方，拿到从目标框下沿到技能栏上方的整段高度（格子区 1080 下至少 5 行、720 下至少 4 行）。
  it("背包在小地图左边、地图名牌下方，顶边与其他系统窗口对齐、向下拿到技能栏上方；角色在左，1920 下两者不重叠（1280 下 8 列背包放不下，允许叠在角色窗口右缘上，窗口规格 5）", () => {
    const bag = defaultWindowRectAt("bag");
    const character = defaultWindowRectAt("character");
    expect(bag.x).toBeGreaterThan(character.x);
    if (VIEW.width >= 1920) expect(overlaps(bag, { left: character.x, top: character.y, right: character.x + character.w, bottom: character.y + character.h })).toBe(false);
    const minimap = hud.find((h) => h.id === "minimap");
    const plate = hud.find((h) => h.id === "map-name");
    const bar = hud.find((h) => h.id === "skill-dock");
    expect(bag.x + bag.w).toBeLessThanOrEqual(minimap?.left ?? 0);
    expect(bag.y).toBeGreaterThanOrEqual(plate?.bottom ?? Number.POSITIVE_INFINITY);
    expect(bag.y + bag.h).toBeLessThanOrEqual(bar?.top ?? 0);
    // 顶边与其他系统窗口对齐后（总指挥 2026-12-16）格子区至少 4 行；1280 下窗口整体缩到 0.8（巡检 2026-12-29），按设计单位看高度。
    expect(windowHeight("bag", VIEW)).toBeGreaterThanOrEqual(VIEW.height >= 1080 ? 500 : 480);
  });

  it("1920 下背包让开小地图左侧那列按钮与小地图，留一个窗口间距（总指挥 2026-12-16）", () => {
    if (VIEW.width < 1920) return;
    const bag = defaultWindowRectAt("bag");
    const column = hud.filter((h) => ["minimap", "map-zoom-in", "map-zoom-out", "map-world", "recall", "target-cycle"].includes(h.id));
    for (const h of column) expect(bag.x + bag.w + 8, h.id).toBeLessThanOrEqual(h.left);
  });

  it("系统窗口统一一条默认顶线（总指挥 2026-12-16）：角色、背包、仓库、商店、境界、任务同时开时顶边对齐", () => {
    const tops = (["character", "bag", "warehouse", "shop", "realm", "quest"] as const).map((id) => defaultWindowRectAt(id).y);
    expect(new Set(tops).size).toBe(1);
  });

  it("境界与功法窗口第一次打开水平居中，在目标框下方（总指挥 2026-12-16：不挨着头像与目标框）", () => {
    expect(WINDOW_IDS).toContain("realm");
    const r = defaultWindowRectAt("realm");
    expect(r.x + r.w / 2).toBe(HUD_DESIGN.width / 2);
    const target = hud.find((h) => h.id === "target");
    expect(r.y).toBeGreaterThanOrEqual(target?.bottom ?? Number.POSITIVE_INFINITY);
  });

  /** 居中；居中会越过小地图与它左侧那列按钮时往左挪，右缘停在那一块左边一个间距处（总指挥 2026-12-28），最多挪到左缘。 */
  const expectCenteredOrClear = (r: DesignRect): void => {
    const block = Math.min(...hud.filter((h) => ["minimap", "map-zoom-in", "map-zoom-out", "map-world", "recall", "target-cycle"].includes(h.id)).map((h) => h.left));
    if ((HUD_DESIGN.width + r.w) / 2 <= block - 8) expect(r.x + r.w / 2).toBe(HUD_DESIGN.width / 2);
    else if (r.x > 0) expect(r.x + r.w).toBe(block - 8);
    else expect(r.x).toBe(0);
  };

  it("地图窗口水平居中，在目标框下方、技能栏上方，不压任务追踪与小地图（WINDOW_IDS 含 map，上面的逐个检查覆盖它）", () => {
    expect(WINDOW_IDS).toContain("map");
    const r = defaultWindowRectAt("map");
    expectCenteredOrClear(r);
    const target = hud.find((h) => h.id === "target");
    expect(r.y).toBeGreaterThanOrEqual(target?.bottom ?? Number.POSITIVE_INFINITY);
  });

  it("商店与仓库一样水平居中，在目标框下方、技能栏上方（WINDOW_IDS 含 shop，上面的逐个检查覆盖它）", () => {
    expect(WINDOW_IDS).toContain("shop");
    const r = defaultWindowRectAt("shop");
    expectCenteredOrClear(r);
    const target = hud.find((h) => h.id === "target");
    const bar = hud.find((h) => h.id === "skill-dock");
    expect(r.y).toBeGreaterThanOrEqual(target?.bottom ?? Number.POSITIVE_INFINITY);
    expect(r.y + r.h).toBeLessThanOrEqual(bar?.top ?? 0);
  });

  it("仓库水平居中，在目标框下方、技能栏上方（WINDOW_IDS 含 warehouse，上面的逐个检查覆盖它）", () => {
    expect(WINDOW_IDS).toContain("warehouse");
    const r = defaultWindowRectAt("warehouse");
    expectCenteredOrClear(r);
    const target = hud.find((h) => h.id === "target");
    const bar = hud.find((h) => h.id === "skill-dock");
    expect(r.y).toBeGreaterThanOrEqual(target?.bottom ?? Number.POSITIVE_INFINITY);
    expect(r.y + r.h).toBeLessThanOrEqual(bar?.top ?? 0);
  });

  it("设置窗口（P2-C11）水平居中，在目标框下方、技能栏上方（WINDOW_IDS 含 settings，上面的逐个检查覆盖它）", () => {
    expect(WINDOW_IDS).toContain("settings");
    const r = defaultWindowRectAt("settings");
    expectCenteredOrClear(r);
  });
});

// 窗口宽度四档（WINDOW_SPEC 第 13 节，总指挥 2026-12-25）：格子窗口（背包、仓库）按列数定宽不套档，
// 停靠窗口对（仓库 + 背包、商店 + 背包）按两扇合计；其余窗口只取 S360 / M560 / L760 / XL960。
describe("窗口宽度四档", () => {
  const TIERS = [360, 560, 760, 960];
  it("非格子窗口的宽度都在四档里", () => {
    const tiered = WINDOW_IDS.filter((id) => !["bag", "warehouse", "shop"].includes(id));
    expect(tiered.filter((id) => !TIERS.includes(WINDOW_SIZE[id].w)).map((id) => `${id}=${WINDOW_SIZE[id].w}`)).toEqual([]);
  });
  it("商店窗口本身是 L 档（停靠的背包另算）", () => {
    expect(DOCK.shopW).toBe(760);
  });
});

describe("技能栏上沿（窗口下沿的上限）", () => {
  it("skillBarTop 等于默认落点里窗口能用到的最低处：1280×720 下地图窗口的底边就在这里", () => {
    const view = { width: 1280, height: 720 };
    const map = defaultWindowRect("map", view);
    expect(skillBarTop(view)).toBe(map.y + map.h);
  });
});

// 巡检 2026-12-29（总指挥裁定 2）：1280 下窗口不缩小，角色窗口盖住聊天页签，商店加背包铺满全宽连小地图也盖住。
describe("窗口随视口等比缩小", () => {
  it("1600 宽及以上不缩；1280 缩到 0.8；之间按宽度线性", () => {
    expect(windowScale({ width: 1920, height: 1080 })).toBe(1);
    expect(windowScale({ width: 1600, height: 900 })).toBe(1);
    expect(windowScale({ width: 1280, height: 720 })).toBe(0.8);
    expect(windowScale({ width: 1440, height: 900 })).toBe(0.9);
  });

  it("1280 下落点按缩放后的大小算：单扇窗口不超过视口宽的 45%，停靠的一对不超过 90%", () => {
    const view = { width: 1280, height: 720 };
    for (const id of ["character", "realm", "settings", "bag"] as const) expect(defaultWindowRect(id, view).w, id).toBeLessThanOrEqual(view.width * 0.45);
    for (const id of ["warehouse", "shop"] as const) expect(defaultWindowRect(id, view).w, id).toBeLessThanOrEqual(view.width * 0.9);
  });

  it("1280 下角色、境界、设置、仓库、商店都不压聊天框；商店不压小地图", () => {
    const view = { width: 1280, height: 720 };
    const hud = placeRects(HUD_LAYOUT.filter((r) => r.transient !== true), view.width, view.height);
    const chat = hud.find((h) => h.id === "chat")!;
    const minimap = hud.find((h) => h.id === "minimap")!;
    for (const id of ["character", "realm", "settings", "warehouse", "shop"] as const) expect(overlaps(defaultWindowRect(id, view), chat), `${id} 压住聊天框`).toBe(false);
    expect(overlaps(defaultWindowRect("shop", view), minimap)).toBe(false);
  });
});
