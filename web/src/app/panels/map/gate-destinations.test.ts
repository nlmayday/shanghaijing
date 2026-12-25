// 区域出口通往哪张图（区域地图写“通往 某地”）：客户端的显示表必须与服务端传送门配置 data/config/world/portals.yaml 一致。
import { readFileSync } from "node:fs";
import { fileURLToPath } from "node:url";
import { describe, expect, it } from "vitest";
import { mapText } from "../../../i18n/map";
import gates from "./gate-destinations.json";

const yaml = readFileSync(fileURLToPath(new URL("../../../../../data/config/world/portals.yaml", import.meta.url)), "utf8");
const portals = Object.fromEntries([...yaml.matchAll(/gate_marker_id:\s*(\w+),\s*destination_map_id:\s*(\w+)/gu)].map((m) => [m[1] ?? "", m[2] ?? ""]));

describe("区域出口目的地表", () => {
  it("与 portals.yaml 的出口与目的地一一对应", () => {
    expect(Object.keys(portals).length).toBeGreaterThanOrEqual(8);
    expect(gates).toEqual(portals);
  });
  it("每个目的地都有地图名文案", () => {
    for (const dest of Object.values(gates)) expect(mapText(`loc.world.map.${dest}`), dest).not.toBe(`loc.world.map.${dest}`);
  });
});
