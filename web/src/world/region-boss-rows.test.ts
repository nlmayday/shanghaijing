import { describe, expect, it } from "vitest";
import { RegionBossState } from "../gen/shj/v1/world_loot_pb";
import { regionBossRowsOf } from "./region-boss-rows";

describe("regionBossRowsOf：世界状态的妖王窗口 → 地图窗口的行（P2-C15）", () => {
  it("按池 ID 排序；存活、等待刷新各自映射；状态未知的不显示", () => {
    const windows = new Map([
      ["w01_fox", { poolId: "w01_fox", monsterTemplateId: "m108", nameKey: "loc.monster.m108.name", state: RegionBossState.RESPAWNING, opensAtUnixMs: 100, closesAtUnixMs: 200 }],
      ["w01_ape", { poolId: "w01_ape", monsterTemplateId: "m109", nameKey: "loc.monster.m109.name", state: RegionBossState.ALIVE, opensAtUnixMs: 0, closesAtUnixMs: 0 }],
      ["w01_x", { poolId: "w01_x", monsterTemplateId: "m1", nameKey: "k", state: RegionBossState.UNSPECIFIED, opensAtUnixMs: 0, closesAtUnixMs: 0 }],
    ]);
    expect(regionBossRowsOf(windows)).toEqual([
      { poolId: "w01_ape", nameKey: "loc.monster.m109.name", state: "alive", opensAtMs: 0, closesAtMs: 0 },
      { poolId: "w01_fox", nameKey: "loc.monster.m108.name", state: "respawning", opensAtMs: 100, closesAtMs: 200 },
    ]);
  });

  it("还没有世界状态：空", () => {
    expect(regionBossRowsOf(undefined)).toEqual([]);
  });
});
