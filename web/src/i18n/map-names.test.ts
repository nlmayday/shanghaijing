// 每张地图的显示名都在主文案表里（data/config/world/maps.yaml 的 display_name_key），否则小地图标题等处显示“未知地图”。
import { readdirSync, readFileSync } from "node:fs";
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

  it("每张地图源里的 name_key（复活点等）都有文案，不漏出键名（界面盘点 2026-12-25：世界地图卡片显示 loc.world.respawn.respawn_bs）", () => {
    const dir = fileURLToPath(new URL("../../../data/maps/", import.meta.url));
    const found = readdirSync(dir, { withFileTypes: true })
      .filter((d) => d.isDirectory())
      .flatMap((d) => {
        try {
          return [...readFileSync(`${dir}${d.name}/map.yaml`, "utf8").matchAll(/name_key:\s*(loc\.[\w.]+)/gu)].map((m) => m[1] ?? "");
        } catch {
          return [];
        }
      });
    expect(found.length).toBeGreaterThanOrEqual(3);
    expect(found.filter((k) => !hasCopy(k))).toEqual([]);
  });
});

// P2-C10 接 S07h：世界地图按服务端地图视图的区域画，区域名是 regions.yaml 的 display_name_key（随世界分包的后加载表）。
describe("区域名文案", () => {
  it("regions.yaml 的每个区域都有显示名", async () => {
    const { zhCNWorldLate } = await import("./locales/zh-CN-world-late");
    const regions = readFileSync(fileURLToPath(new URL("../../../data/config/world/regions.yaml", import.meta.url)), "utf8");
    const regionKeys = [...regions.matchAll(/display_name_key:\s*(loc\.world\.region\.\S+?)[,}]/gu)].map((m) => m[1] ?? "");
    expect(regionKeys.length).toBeGreaterThanOrEqual(5);
    expect(regionKeys.filter((k) => !(k in zhCNWorldLate))).toEqual([]);
  });
});
