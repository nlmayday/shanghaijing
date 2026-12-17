// 阻挡的画法按地图图集选（town01 2026-12-17）：野外是岩台（岩石顶、崖面、崖顶草地），山海城的坊院是矮石台（坊院铺地顶、两色侧面、不画崖面与草地）。
import { describe, expect, it } from "vitest";
import config from "../render-config.json";
import { atlasFor } from "./atlas-layout";
import { blockerDrawn, blockerStyleOf } from "./blocker-style";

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

describe("哪些阻挡画成台（town01 第二版 2026-12-17）", () => {
  it("摆件占地阻挡 prop:<件 id> 任何地图都不画（摆件自己的图就是它）", () => {
    expect(blockerDrawn("prop:sh_house_3", atlasFor("w01"))).toBe(false);
    expect(blockerDrawn("prop:qh_fence_12", atlasFor("town01"))).toBe(false);
    expect(blockerDrawn("blk_qh_cliff_1", atlasFor("w01"))).toBe(true);
  });

  it("摆件背后的隐形补缝阻挡 pfill_<…> 任何地图都不画（D18）", () => {
    expect(blockerDrawn("pfill_qh_3", atlasFor("w01"))).toBe(false);
    expect(blockerDrawn("pfill_sh_1", atlasFor("town01"))).toBe(false);
  });

  it("山海城城墙与补墙阻挡不画（墙由 props 里的墙件画），坊院阻挡照画矮台", () => {
    const town = atlasFor("town01");
    expect(blockerDrawn("blk_sh_wall_3", town)).toBe(false);
    expect(blockerDrawn("blk_sh_fill_7", town)).toBe(false);
    expect(blockerDrawn("blk_sh_1", town)).toBe(true);
  });
});

describe("w02 阻挡画法（总指挥 2026-12-17）", () => {
  it("深水 blk_bs_2、blk_bs_4 与芦荡 blk_bs_1 不画台不画崖（深水靠 deep 地表、芦荡靠芦苇摆件）", () => {
    const marsh = atlasFor("w02");
    for (const id of ["blk_bs_1", "blk_bs_2", "blk_bs_4"]) expect(blockerDrawn(id, marsh), id).toBe(false);
    expect(blockerStyleOf(marsh).cliffs).toBe(false);
  });
});
