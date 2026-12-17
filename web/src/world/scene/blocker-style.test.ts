// 阻挡的画法按地图图集选（town01 2026-12-17）：野外是岩台（岩石顶、崖面、崖顶草地），山海城的坊院是矮石台（坊院铺地顶、两色侧面、不画崖面与草地）。
import { describe, expect, it } from "vitest";
import config from "../render-config.json";
import { atlasFor } from "./atlas-layout";
import { blockerStyleOf } from "./blocker-style";

describe("阻挡画法", () => {
  it("野外（默认图集）：岩石顶（没有就石面），崖面、崖顶草地，台高取 blockers.heightM", () => {
    expect(blockerStyleOf(atlasFor("w01"))).toEqual({ top: ["rock", "stone"], heightM: config.blockers.heightM, cliffs: true, plateau: true });
  });

  it("山海城：坊院铺地顶、矮台、不画崖面与崖顶草地；地表不抖边（城里街道是直线）", () => {
    const town = atlasFor("town01");
    const s = blockerStyleOf(town);
    expect(s.top).toEqual(["courtyard"]);
    expect(s.cliffs).toBe(false);
    expect(s.plateau).toBe(false);
    expect(s.heightM).toBeGreaterThan(0);
    expect(s.heightM).toBeLessThan(config.blockers.heightM);
    expect(town.jitterAmpM).toBe(0);
  });
});
