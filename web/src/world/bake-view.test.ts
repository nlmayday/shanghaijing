import { describe, expect, it } from "vitest";
import { createZoomController, sceneZoomAt } from "./camera-zoom";
import { parseBakedMap } from "./predict/bake-map";
import { whiteboxFromBake } from "./predict/nav-source";
import { readSampleJson } from "./predict/testing";
import renderConfig from "./render-config.json";

const bake = parseBakedMap(readSampleJson("expected.bake.json"));
const map = whiteboxFromBake(bake, { xMm: 3500, yMm: 3500 });

describe("烘焙产物的镜头区与区域", () => {
  it("读出镜头系数、镜头区、安全区、刷怪圈、出生点", () => {
    expect(bake.cameraZoom).toBe(1);
    expect(bake.cameraZones.map((z) => [z.id, z.zoom, z.shape.kind])).toEqual([
      ["cz_arena", 0.75, "circle"],
      ["cz_east", 0.6, "polygon"],
    ]);
    expect(bake.safeZones.map((z) => z.shape.kind)).toEqual(["polygon", "circle"]);
    expect(bake.spawnCircles.map((z) => z.id)).toEqual(["pool_a"]);
    expect(bake.spawnPoints).toEqual([{ id: "spawn_main", xMm: 3500, yMm: 3500 }]);
  });

  it("白盒视图里：圆形安全区与刷怪圈成区域，多边形安全区单独列出", () => {
    expect(map.zones.map((z) => [z.kind, z.x, z.y, z.r])).toEqual([
      ["safe", 17, 4, 2],
      ["spawn", 4, 15, 2.5],
    ]);
    expect(map.zonePolygons.map((z) => [z.id, z.kind])).toEqual([["safe_camp", "safe"]]);
  });
});

describe("进入镜头区时系数切换", () => {
  it("圆形与多边形镜头区取区内系数，区外取地图默认", () => {
    expect(sceneZoomAt(map, { x: 5, y: 15 })).toBe(0.75);
    expect(sceneZoomAt(map, { x: 16, y: 4 })).toBe(0.6);
    expect(sceneZoomAt(map, { x: 3, y: 3 })).toBe(1);
  });

  it("系数低于 0.6 按 0.6", () => {
    const low = { ...map, cameraZones: [{ id: "x", zoom: 0.4, shape: { kind: "circle", x: 1, y: 1, r: 1 } as const }] };
    expect(sceneZoomAt(low, { x: 1, y: 1 })).toBe(0.6);
  });

  it("按渲染配置的 600 毫秒平滑切换", () => {
    expect(renderConfig.sceneZoomTransitionMs).toBe(600);
    const z = createZoomController(renderConfig.sceneZoomTransitionMs);
    z.setTarget(sceneZoomAt(map, { x: 5, y: 15 }));
    z.tick(300);
    expect(z.current()).toBeLessThan(1);
    expect(z.current()).toBeGreaterThan(0.75);
    z.tick(300);
    expect(z.current()).toBeCloseTo(0.75, 9);
  });
});
