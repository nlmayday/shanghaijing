// @vitest-environment jsdom
import { cleanup, fireEvent, render, screen, within } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import { lookupCopy } from "../../../i18n";
import { tm } from "../../../i18n/map";
import { MapWindow, type MapWindowProps } from "./MapWindow";
import { REGION, WORLD } from "./test-helpers";
import { worldChartOf } from "./world-chart";
import { WINDOW_SIZE, windowHeight } from "../window-layout";

afterEach(cleanup);

const props = (over: Partial<MapWindowProps> = {}): MapWindowProps => ({
  phase: "ready",
  world: WORLD,
  region: REGION,
  teleportBlock: null,
  teleport: { state: "idle" },
  inline: true,
  initial: { x: 0, y: 0 },
  onClose: vi.fn(),
  onTeleport: vi.fn(),
  onDecision: vi.fn(),
  ...over,
});

const open = (over: Partial<MapWindowProps> = {}): MapWindowProps => {
  const p = props(over);
  render(<MapWindow {...p} />);
  return p;
};

const win = (): HTMLElement => screen.getByRole("dialog", { name: tm("loc.ui.map.title") });
const card = (id: string): HTMLElement | null => win().querySelector(`[data-region-id='${id}']`);
const tab = (id: "world" | "region"): HTMLElement => screen.getByRole("tab", { name: new RegExp(tm(`loc.ui.map.tab.${id}`), "u") });

describe("世界地图（UI-MAP-001）", () => {
  it("已发现的区域显示名字、风险、营地与界碑状态；当前区域有标记", () => {
    open();
    expect(win().querySelector("[data-screen='UI-MAP-001']")).not.toBeNull();
    const hub = card("hub") as HTMLElement;
    expect(hub.textContent).toContain("test.region.hub");
    expect(hub.textContent).toContain(tm("loc.ui.map.risk.safe"));
    expect(hub.textContent).toContain("test.camp.hub_station");
    expect(hub.textContent).toContain(tm("loc.ui.map.waystone.active"));
    expect(card("qq")?.textContent).toContain(tm("loc.ui.map.world.current"));
  });

  it("未发现的区域显示为未知，不泄露名字与营地", () => {
    open();
    const cy = card("cy") as HTMLElement;
    expect(cy.dataset["known"]).toBe("false");
    expect(cy.textContent).toContain(tm("loc.ui.map.world.unknown"));
    expect(win().textContent).not.toContain("test.region.cy");
    expect(win().textContent).not.toContain("test.camp.cy_camp");
  });

  it("已发现区域里未到达的营地不显示", () => {
    open();
    expect(win().textContent).not.toContain("test.camp.hs_camp");
  });

  it("关闭与容量按服务端档位显示", () => {
    open({ world: { regions: [{ ...WORLD.regions[0]!, closed: true, load: "full" }] } });
    expect(card("hub")?.textContent).toContain(tm("loc.ui.map.world.closed"));
    expect(card("hub")?.textContent).toContain(tm("loc.ui.map.load.full"));
  });

  it("服务端没给容量档位（世界接线、地图合同之前）：不显示人数", () => {
    open({ world: { regions: [{ ...WORLD.regions[0]!, load: null }] } });
    expect(card("hub")?.querySelector("[data-load]")).toBeNull();
  });

  it("已激活界碑可打开传送确认，确认报告营地 ID 与决定", () => {
    const p = open();
    fireEvent.click(within(card("hub") as HTMLElement).getByRole("button", { name: tm("loc.ui.map.teleport.open") }));
    const dialog = screen.getByRole("dialog", { name: tm("loc.ui.map.teleport.title") });
    expect(dialog.querySelector("[data-fact='cost']")?.textContent).toContain(tm("loc.ui.map.teleport.cost", { amount: 50 }));
    fireEvent.click(within(dialog).getByRole("button", { name: tm("loc.ui.map.teleport.ok") }));
    expect(p.onDecision).toHaveBeenCalledWith("confirm");
    expect(p.onTeleport).toHaveBeenCalledWith("hub_station", expect.any(String));
  });

  it("当前所在的营地没有传送按钮", () => {
    open();
    expect(within(card("qq") as HTMLElement).queryByRole("button", { name: tm("loc.ui.map.teleport.open") })).toBeNull();
  });

  it("没有任何区域时为空态", () => {
    open({ world: { regions: [] } });
    expect(win().textContent).toContain(tm("loc.ui.map.world.empty"));
  });
});

describe("区域地图（UI-MAP-002）", () => {
  it("显示入口、复活点、任务目标、营地与界碑，图上与列表一致", () => {
    open({ initialTab: "region" });
    const page = win().querySelector("[data-screen='UI-MAP-002']") as HTMLElement;
    for (const key of ["test.point.exit", "test.point.respawn", "test.point.quest", "test.point.camp", "test.point.stone"]) expect(page.textContent).toContain(key);
    for (const kind of ["exit", "respawn", "quest", "camp", "waystone"]) expect(page.querySelector(`svg [data-mark='${kind}']`), kind).not.toBeNull();
  });

  it("不显示敌对玩家、未发现的稀有怪和隐蔽资源（视图里有也过滤掉），也不画实时的其他实体", () => {
    open({ initialTab: "region" });
    const page = win().querySelector("[data-screen='UI-MAP-002']") as HTMLElement;
    for (const key of ["test.point.enemy", "test.point.rare", "test.point.ore"]) expect(page.textContent).not.toContain(key);
    expect(page.querySelector("[data-mark='player']")).toBeNull();
    expect(page.querySelector("[data-mark='monster']")).toBeNull();
    expect(page.querySelector("[data-mark='self']")).not.toBeNull();
  });

  // UI 逐屏第 7 条（总指挥 2026-12-30）：底图按地图长宽比画在框里，框比地图宽，左右留大块深色空边。框按地图长宽比收窄。
  it("地图框按地图的长宽比（宽米数 / 高米数）", () => {
    open({ initialTab: "region" });
    const frame = win().querySelector(".map-area__map") as HTMLElement;
    const svg = frame.querySelector("svg.hud-map") as SVGElement;
    const [, , w, h] = (svg.getAttribute("viewBox") ?? "").split(" ");
    expect(frame.style.getPropertyValue("--map-aspect")).toBe(`${w} / ${h}`);
  });

  it("从世界地图标签页切到区域地图", () => {
    open();
    fireEvent.click(tab("region"));
    expect(win().querySelector("[data-screen='UI-MAP-002']")).not.toBeNull();
  });

  it("当前位置没有区域地图时，区域页为空态", () => {
    open({ initialTab: "region", region: null });
    expect(win().textContent).toContain(tm("loc.ui.map.region.empty"));
  });
});

describe("五种状态", () => {
  it("加载、错误、禁用", () => {
    open({ phase: "loading" });
    expect(win().textContent).toContain(lookupCopy("loc.ui.common.loading"));
    cleanup();
    open({ phase: "error", errorText: "E1" });
    expect(win().textContent).toContain("E1");
    cleanup();
    open({ phase: "disabled", disabledReason: "D1" });
    expect(win().textContent).toContain("D1");
  });
});

describe("世界地图水墨示意图（界面改造第五步，总指挥选方案 3）", () => {
  const chartOpen = () => open({ world: { ...WORLD, chart: worldChartOf("w02") } });
  it("每张图一个节点、每条传送门一条路；当前所在写地图名并标出", () => {
    chartOpen();
    const chart = screen.getByTestId("world-chart");
    expect(chart.querySelectorAll("[data-chart-node]")).toHaveLength(4);
    expect(chart.querySelectorAll("[data-chart-edge]")).toHaveLength(4);
    const cur = chart.querySelector("[data-chart-node='w02']");
    expect(cur?.getAttribute("data-current")).toBe("true");
    expect(cur?.textContent).toContain("黑水泽");
  });
  it("未发现的图只写“未知区域”，不露名字", () => {
    chartOpen();
    const city = screen.getByTestId("world-chart").querySelector("[data-chart-node='town01']");
    expect(city?.getAttribute("data-known")).toBe("false");
    expect(city?.textContent).toBe(tm("loc.ui.map.world.unknown"));
  });
  it("示意图旁边仍列出当前区域的卡片（风险、营地）", () => {
    chartOpen();
    expect(card("qq")).not.toBeNull();
  });
});

describe("区域地图：妖王刷新窗口（P2-C15）", () => {
  it("给了妖王：列出名字与状态，不画位置；没给不出这一组", () => {
    const bosses = [{ poolId: "w01_fox", nameKey: "loc.monster.m108.name", state: "alive" as const, opensAtMs: 0, closesAtMs: 0 }];
    open({ initialTab: "region", region: { ...REGION, bosses } });
    const group = win().querySelector("[data-kind='boss']");
    expect(group?.textContent).toContain(tm("loc.ui.map.boss.title"));
    expect(group?.textContent).toContain(tm("loc.ui.map.boss.alive"));
    expect(group?.querySelector("[data-point-id='w01_fox']")).not.toBeNull();
    cleanup();
    open({ initialTab: "region" });
    expect(win().querySelector("[data-kind='boss']")).toBeNull();
  });
});

// P2-C10 接 S07h（总指挥 2026-12-27）：服务端视图没有风险、关闭、容量——不显示、不放占位；区域没有界碑不写“还没有到达营地”。
describe("服务端视图没给的项不显示", () => {
  const bare = { ...WORLD, hideEmptyCamps: true, regions: WORLD.regions.map((r) => ({ ...r, risk: null, load: null, closed: false, camps: r.regionId === "qq" ? r.camps : [] })) };

  it("世界地图区域卡片没有风险与容量", () => {
    open({ world: bare });
    expect(win().querySelector(".map-risk")).toBeNull();
    expect(win().querySelector(".map-region__load")).toBeNull();
  });

  it("区域没有营地时不写提示", () => {
    open({ world: bare });
    expect(within(card("hub") as HTMLElement).queryByText(tm("loc.ui.map.world.no_camp"))).toBeNull();
  });

  it("区域地图没有风险行", () => {
    open({ region: { ...REGION, risk: null } });
    fireEvent.click(tab("region"));
    expect(win().querySelector(".map-risk")).toBeNull();
  });

  it("未激活的界碑在地点列表里标出", () => {
    open({ region: { ...REGION, points: [{ pointId: "stone2", kind: "waystone", x: 1, y: 1, labelKey: "test.point.stone2", inactive: true }] } });
    fireEvent.click(tab("region"));
    expect(win().querySelector("[data-point-id='stone2']")?.textContent).toMatch(/（未激活）$/u);
  });
});

describe("窗口高度（总指挥 2026-12-28：1280 下不压技能栏）", () => {
  it("游戏页里按当前视口取高度：1280×720 下矮于规格高度，内容在窗口里滚动；1920×1080 下照规格", () => {
    const was = { w: window.innerWidth, h: window.innerHeight };
    const height = (): number => Number(win().style.getPropertyValue("--win-h"));
    try {
      Object.defineProperty(window, "innerWidth", { configurable: true, value: 1280 });
      Object.defineProperty(window, "innerHeight", { configurable: true, value: 720 });
      open({ inline: false });
      expect(height()).toBe(windowHeight("map", { width: 1280, height: 720 }));
      expect(height()).toBeLessThan(WINDOW_SIZE.map.h);
      cleanup();
      Object.defineProperty(window, "innerWidth", { configurable: true, value: 1920 });
      Object.defineProperty(window, "innerHeight", { configurable: true, value: 1080 });
      open({ inline: false });
      expect(height()).toBe(WINDOW_SIZE.map.h);
    } finally {
      Object.defineProperty(window, "innerWidth", { configurable: true, value: was.w });
      Object.defineProperty(window, "innerHeight", { configurable: true, value: was.h });
    }
  });
});
