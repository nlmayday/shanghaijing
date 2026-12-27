import { describe, expect, it } from "vitest";
import { tm } from "../../../i18n/map";
import { bossStatusText, labelledMarksOf, marksOf, offerOf, pointLabel, shownPoints, shownRegions, teleportBlockOf, type RegionBossRow } from "./map-model";
import { camp, OFFER, REGION, region, WORLD } from "./test-helpers";

describe("世界地图的显示过滤（UI-MAP-001）", () => {
  it("未发现的区域只剩“未知”：不带名字、不带营地", () => {
    const shown = shownRegions(WORLD);
    const cy = shown.find((r) => (r.known ? r.region.regionId : r.regionId) === "cy");
    expect(cy).toEqual({ known: false, regionId: "cy" });
  });

  it("已发现的区域只带已发现的营地", () => {
    const shown = shownRegions(WORLD);
    const hs = shown.find((r) => r.known && r.region.regionId === "hs");
    expect(hs?.known && hs.region.camps).toEqual([]);
    const hub = shown.find((r) => r.known && r.region.regionId === "hub");
    expect(hub?.known && hub.region.camps.map((c) => c.campId)).toEqual(["hub_station"]);
  });
});

describe("区域地图的显示过滤（UI-MAP-002）", () => {
  it("只留入口、复活点、任务目标、营地、界碑；敌对玩家、稀有怪、隐蔽资源即使在视图里也不显示", () => {
    const kinds = shownPoints(REGION.points).map((p) => p.kind);
    expect(kinds.sort()).toEqual(["camp", "exit", "quest", "respawn", "waystone"]);
  });

  it("小地图标记由过滤后的地点得出", () => {
    expect(marksOf(shownPoints(REGION.points)).map((m) => m.kind)).not.toContain("enemy_player");
  });
});

describe("传送报价与禁止状态（UI-MAP-003）", () => {
  it("界碑已激活、不是当前营地、服务端给了费用才有报价；费用原样取服务端", () => {
    expect(offerOf(region("hub", { risk: "safe" }), camp("hub_station", { costLingshi: 57 }))).toEqual({ ...OFFER, costLingshi: 57 });
    expect(offerOf(region("qq"), camp("qq_camp", { current: true }))).toBeNull();
    expect(offerOf(region("qq"), camp("x", { waystoneActive: false }))).toBeNull();
    expect(offerOf(region("qq"), camp("x", { costLingshi: null }))).toBeNull();
  });

  it("目的地未发现时先报“未发现”，否则用服务端给的禁止状态", () => {
    expect(teleportBlockOf({ ...OFFER, discovered: false }, null)).toBe("undiscovered");
    expect(teleportBlockOf({ ...OFFER, discovered: false }, "combat")).toBe("undiscovered");
    expect(teleportBlockOf(OFFER, "combat")).toBe("combat");
    expect(teleportBlockOf(OFFER, null)).toBeNull();
  });
});

describe("地点名称（界面改造第五步）", () => {
  it("出口有目的地时写“通往 某地”，未开放的加“（未开放）”；没有目的地用通用名", () => {
    expect(pointLabel({ pointId: "g", kind: "exit", x: 0, y: 0, labelKey: "loc.ui.map.site.exit", destMapId: "town01" })).toBe(tm("loc.ui.map.site.exit_to", { name: "山海城" }));
    expect(pointLabel({ pointId: "g", kind: "exit", x: 0, y: 0, labelKey: "loc.ui.map.site.exit_closed", destMapId: "w03" })).toBe(tm("loc.ui.map.site.exit_to_closed", { name: "赤炎山" }));
    expect(pointLabel({ pointId: "g", kind: "exit", x: 0, y: 0, labelKey: "loc.ui.map.site.exit" })).toBe(tm("loc.ui.map.site.exit"));
  });
});

// P2-C15 妖王刷新窗口（A11）：区域地图只写状态与时间窗，不给位置。
describe("bossStatusText", () => {
  const at = (h: number, m: number): number => new Date(2026, 11, 26, h, m).getTime();
  const row = (state: RegionBossRow["state"], opens = 0, closes = 0): RegionBossRow => ({ poolId: "w01_fox", nameKey: "loc.monster.m108.name", state, opensAtMs: opens, closesAtMs: closes });

  it("存活：写已现身", () => {
    expect(bossStatusText(row("alive"), at(14, 0))).toBe(tm("loc.ui.map.boss.alive"));
  });

  it("等待刷新、时间窗未到：写时间窗（时:分，补零）", () => {
    expect(bossStatusText(row("respawning", at(14, 5), at(14, 30)), at(13, 50))).toBe(tm("loc.ui.map.boss.window", { from: "14:05", to: "14:30" }));
  });

  it("时间窗已开、还没刷出：写即将现身", () => {
    expect(bossStatusText(row("respawning", at(14, 5), at(14, 30)), at(14, 10))).toBe(tm("loc.ui.map.boss.soon"));
  });
});

// 总指挥 2026-12-27 验收：泽畔寨一团（营地、界碑、复活点、自己、出口）挤在一起，“通往 山海城”压在营地图标上。
// 出口名往没有别的标记的一侧写；两侧都挤时不在图上写名字（右侧列表里有）。
describe("区域地图出口名的位置", () => {
  const exit = (x: number, y: number) => ({ pointId: "e", kind: "exit" as const, x, y, labelKey: "loc.ui.map.site.exit" });
  const camp = (x: number, y: number) => ({ pointId: `c${x}`, kind: "camp" as const, x, y, labelKey: "loc.ui.map.site.camp" });

  it("右边有营地：名字写到左边", () => {
    const [m] = labelledMarksOf([exit(98, 204), camp(110, 190)], { x: 0, y: 0 }, 220);
    expect(m?.labelSide).toBe("left");
  });

  it("周围空：按默认（左半边向右写）", () => {
    const [m] = labelledMarksOf([exit(60, 100), camp(160, 20)], { x: 200, y: 200 }, 220);
    expect(m?.labelSide).toBe("right");
  });

  it("自己的位置也算", () => {
    const [m] = labelledMarksOf([exit(60, 100)], { x: 70, y: 102 }, 220);
    expect(m?.labelSide).toBe("left");
  });

  it("两侧都挤或另一侧出图：不写名字", () => {
    const [both] = labelledMarksOf([exit(100, 100), camp(110, 100), camp(90, 100)], { x: 0, y: 0 }, 220);
    expect(both?.label).toBeUndefined();
    const [edge] = labelledMarksOf([exit(10, 100), camp(20, 100)], { x: 200, y: 0 }, 220);
    expect(edge?.label).toBeUndefined();
  });
});
