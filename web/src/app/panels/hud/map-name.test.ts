// HUD 地图名（MapCluster.mapName）：试验场实例的地图 ID 带 #rN 后缀（test_range#r3、w01#r1），按原图取名；试验场本身叫“试验场”。
import { describe, expect, it } from "vitest";
import { th } from "../../../i18n/hud";
import { mapName } from "./MapCluster";

describe("HUD 地图名", () => {
  it("没有后缀按地图 ID 取名；取不到时显示未知地图", () => {
    expect(mapName("w01")).toBe("青丘外围");
    expect(mapName("no_such_map")).toBe(th("loc.ui.hud.map.name_unknown"));
    expect(mapName("")).toBe(th("loc.ui.hud.map.name_unknown"));
  });

  it("试验场实例去掉 #rN 后缀取名", () => {
    expect(mapName("test_range#r3")).toBe("试验场");
    expect(mapName("w01#r1")).toBe("青丘外围");
  });
});
