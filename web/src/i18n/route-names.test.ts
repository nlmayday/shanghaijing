// 区域传送路线名（data/config/npc/transport.yaml 的 display_name_key）都要有文案，否则传送窗口显示键名
// （界面改造实机截图 2026-12-25：黑水泽乌伯的传送窗口显示 loc.npc.route.bs_city）。
import { readFileSync } from "node:fs";
import { fileURLToPath } from "node:url";
import { describe, expect, it } from "vitest";
import { t } from ".";
import { mapText } from "./map";

const yaml = readFileSync(fileURLToPath(new URL("../../../data/config/npc/transport.yaml", import.meta.url)), "utf8");
const routes = [...yaml.matchAll(/display_name_key:\s*(loc\.npc\.route\.[\w]+),\s*origin:\s*(\w+),\s*destination:\s*(\w+)/gu)].map((m) => ({ key: m[1] ?? "", destination: m[3] ?? "" }));

describe("传送路线名文案", () => {
  it("transport.yaml 的每条路线都有路线名", () => {
    expect(routes.length).toBeGreaterThanOrEqual(6);
    // 传送窗口用 mapText 取（先主表、再地图表）；路线名随地图分包放在地图表，不占登录前的包体。
    expect(routes.filter((r) => mapText(r.key) === r.key).map((r) => r.key)).toEqual([]);
  });

  it("路线名就是目的地的地图名（同一张图同一个叫法）", () => {
    const text = t as unknown as (key: string) => string;
    for (const r of routes) expect(mapText(r.key), r.key).toBe(text(`loc.world.map.${r.destination}`));
  });
});
