import { Container } from "pixi.js";
import { describe, expect, it } from "vitest";
import type { WhiteboxMap } from "../map";
import config from "../render-config.json";
import { createGround, type GroundChunkRect, type GroundSource } from "./ground";

const map = { bounds: { width: 220, height: 220 } } as unknown as WhiteboxMap;

function recording(): { source: GroundSource; asked: GroundChunkRect[] } {
  const asked: GroundChunkRect[] = [];
  return { asked, source: { drawChunk: (r) => (asked.push(r), new Container()) } };
}

describe("地面分块：渲染层只依赖可替换的地面来源", () => {
  it("只向来源要镜头附近的块，每块只要一次；块范围夹在地图外沿 edgeMarginM 以内", () => {
    const { source, asked } = recording();
    const ground = createGround(map, source);
    ground.cull({ x: 110, y: 110 }, 1);
    const first = asked.length;
    expect(first).toBeGreaterThan(0);
    expect(first).toBeLessThan(Math.ceil(220 / config.ground.chunkM) ** 2);
    ground.cull({ x: 110, y: 110 }, 1);
    expect(asked.length).toBe(first);
    for (const r of asked) {
      expect(r.x1).toBeLessThanOrEqual(220 + config.ground.edgeMarginM);
      expect(r.x0).toBeGreaterThanOrEqual(-config.ground.edgeMarginM);
      expect(r.x1 - r.x0).toBeLessThanOrEqual(config.ground.chunkM);
    }
  });

  it("镜头移开后远处的块隐藏、新到的块再画", () => {
    const { source, asked } = recording();
    const ground = createGround(map, source);
    ground.cull({ x: 20, y: 20 }, 1);
    const near = asked.length;
    ground.cull({ x: 200, y: 200 }, 1);
    expect(asked.length).toBeGreaterThan(near);
    const hidden = ground.node.children.filter((c) => !c.visible).length;
    expect(hidden).toBeGreaterThan(0);
  });
});

describe("地图外沿（w01 地图外黑三角）：地表向外延伸 edgeMarginM，镜头在角上也铺得到", () => {
  it("镜头在地图角上时要到地图外的块", () => {
    const { source, asked } = recording();
    createGround(map, source).cull({ x: 2, y: 2 }, 1);
    expect(asked.some((r) => r.x0 < 0)).toBe(true);
    expect(asked.some((r) => r.y0 < 0)).toBe(true);
    expect(Math.min(...asked.map((r) => r.x0))).toBeGreaterThanOrEqual(-config.ground.edgeMarginM);
  });
});

describe("换地面来源（图集加载完成后替换程序化地面，P1-C20）", () => {
  it("已画过的块用新来源重画，旧块移除；之后新到的块也用新来源", () => {
    const a = recording();
    const b = recording();
    const ground = createGround(map, a.source);
    ground.cull({ x: 110, y: 110 }, 1);
    const built = a.asked.length;
    ground.replaceSource(b.source);
    expect(b.asked.length).toBe(built);
    expect(ground.node.children.length).toBe(built);
    ground.cull({ x: 20, y: 20 }, 1);
    expect(a.asked.length).toBe(built);
    expect(b.asked.length).toBeGreaterThan(built);
  });
});
