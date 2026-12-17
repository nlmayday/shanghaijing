// 小地图按 data-material 取色（hud.css）：客户端认得的每种地表材质（默认图集与各地图图集）都要有填色与描边规则，
// 否则那块在小地图上不着色（town01 2026-12-17：street/plaza/courtyard/verge 上线后小地图几乎全黑）。
import { readFileSync } from "node:fs";
import { describe, expect, it } from "vitest";
import config from "../../../world/render-config.json";

const css = readFileSync(new URL("./hud.css", import.meta.url), "utf8");
const materials = new Set<string>([
  ...Object.keys(config.ground.atlas.materials),
  ...Object.values(config.ground.atlasByMap).flatMap((a) => Object.keys(a.materials)),
]);
materials.delete("rock");

describe("小地图材质颜色", () => {
  it.each([...materials])("%s 有区域填色与路线描边", (m) => {
    expect(css).toContain(`.hud-map__area[data-material="${m}"]`);
    expect(css).toContain(`.hud-map__ground[data-material="${m}"]`);
    expect(css).toContain(`.hud-map__path[data-material="${m}"]`);
  });
});
