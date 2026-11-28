import { describe, expect, it } from "vitest";
import whitebox from "./data/whitebox-qh.json";
import { createZoomController, MIN_SCENE_ZOOM, sceneZoomAt } from "./camera-zoom";
import { parseWhiteboxMap } from "./map";

const map = parseWhiteboxMap(whitebox);

describe("镜头系数平滑切换", () => {
  it("默认 1，不小于 0.6", () => {
    const z = createZoomController(600);
    expect(z.current()).toBe(1);
    z.setTarget(0.3);
    z.tick(10_000);
    expect(z.current()).toBe(MIN_SCENE_ZOOM);
    expect(MIN_SCENE_ZOOM).toBe(0.6);
  });

  it("进入场地时平滑切换：不跳变、单调、到时长正好到位", () => {
    const z = createZoomController(600);
    z.setTarget(0.75);
    const seen: number[] = [];
    for (let t = 0; t < 600; t += 100) {
      z.tick(100);
      seen.push(z.current());
    }
    expect(seen[0]).toBeGreaterThan(0.75);
    expect(seen[0]).toBeLessThan(1);
    for (let i = 1; i < seen.length; i += 1) expect(seen[i]).toBeLessThanOrEqual(seen[i - 1] ?? 1);
    expect(seen.at(-1)).toBeCloseTo(0.75, 9);
  });

  it("半途改目标从当前值继续，不回到起点", () => {
    const z = createZoomController(600);
    z.setTarget(0.6);
    z.tick(300);
    const mid = z.current();
    z.setTarget(1);
    z.tick(1);
    expect(Math.abs(z.current() - mid)).toBeLessThan(0.01);
  });

  it("控制器只有场景能设目标，没有给玩家拉远的入口", () => {
    expect(Object.keys(createZoomController(600)).sort()).toEqual(["current", "setTarget", "tick"]);
  });
});

describe("场地的镜头系数", () => {
  it("在给了系数的场地里取场地值，其余取地图默认", () => {
    const boss = map.zones.find((z) => z.kind === "boss");
    if (!boss) throw new Error("假数据缺首领场地");
    expect(sceneZoomAt(map, { x: boss.x, y: boss.y })).toBe(boss.cameraZoom);
    expect(sceneZoomAt(map, map.spawn)).toBe(1);
  });
});
