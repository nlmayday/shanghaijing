// NPC 临时外观（npc-looks.json）：各地图启用的 NPC 都要有一套，否则全落成同一套默认绿衣、分不出谁是谁
// （总指挥 2026-12-25：W03 营地 7 人一模一样）。地图里 NPC 标记 id 为 npc_<区>_<号>[_<图>]_stand，取前段即 npc_id。
import { readdirSync, readFileSync } from "node:fs";
import { describe, expect, it } from "vitest";
import looks from "./npc-looks.json";

const MAPS = new URL("../../../data/maps/", import.meta.url);
const NPC_LINE = /\{id: (npc_[a-z]+_\d+)[a-z0-9_]*, marker_type: NPC,[^}]*enabled: true/gu;

const enabledNpcs = (): string[] =>
  readdirSync(MAPS).flatMap((dir) => {
    let text = "";
    try {
      text = readFileSync(new URL(`${dir}/map.yaml`, MAPS), "utf8");
    } catch {
      return [];
    }
    return [...text.matchAll(NPC_LINE)].map((m) => m[1] ?? "");
  });

describe("NPC 临时外观", () => {
  it("地图上启用的 NPC 都有一套外观", () => {
    const have = looks.looks as Record<string, unknown>;
    expect([...new Set(enabledNpcs())].filter((id) => have[id] === undefined)).toEqual([]);
  });

  it("赤炎山营地 7 人外观两两不同", () => {
    const ids = ["npc_cy_01", "npc_cy_02", "npc_cy_05", "npc_cy_06", "npc_cy_07", "npc_kl_02", "npc_cx_01"];
    const have = looks.looks as Record<string, unknown>;
    expect(new Set(ids.map((id) => JSON.stringify(have[id] ?? null))).size).toBe(ids.length);
  });
});
