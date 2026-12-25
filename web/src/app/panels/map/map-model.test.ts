import { describe, expect, it } from "vitest";
import { tm } from "../../../i18n/map";
import { marksOf, offerOf, pointLabel, shownPoints, shownRegions, teleportBlockOf } from "./map-model";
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
