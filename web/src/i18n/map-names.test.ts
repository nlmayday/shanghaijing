// 每张地图的显示名都在主文案表里（data/config/world/maps.yaml 的 display_name_key），否则小地图标题等处显示“未知地图”。
import { readFileSync } from "node:fs";
import { fileURLToPath } from "node:url";
import { describe, expect, it } from "vitest";
import { hasCopy } from ".";

const maps = readFileSync(fileURLToPath(new URL("../../../data/config/world/maps.yaml", import.meta.url)), "utf8");
const keys = [...maps.matchAll(/display_name_key:\s*(loc\.world\.map\.\S+)/gu)].map((m) => m[1] ?? "");

describe("地图名文案", () => {
  it("maps.yaml 列出的每张地图都有显示名", () => {
    expect(keys.length).toBeGreaterThanOrEqual(3);
    expect(keys.filter((k) => !hasCopy(k))).toEqual([]);
  });
});
