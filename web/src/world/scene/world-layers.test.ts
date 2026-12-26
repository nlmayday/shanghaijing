import { Container, RenderLayer } from "pixi.js";
import { describe, expect, it } from "vitest";
import { LAYER_ORDER, makeLayers } from "./world-scene";

describe("世界图层顺序", () => {
  // 总指挥 2026-12-26 伤害数字二改：数字层画在名字层之上（名字层又在预警之上），所以数字也在预警之上。
  it("预警层高于单位（角色、怪物）；伤害数字层高于名字层、低于调试层", () => {
    const world = new Container();
    const layers = makeLayers(world);
    const index = (c: Container): number => world.children.indexOf(c);
    expect(index(layers.telegraph)).toBeGreaterThan(index(layers.units));
    expect(index(layers.damage)).toBeGreaterThan(index(layers.labels));
    expect(index(layers.damage)).toBeLessThan(index(layers.debug));
  });

  it("预警层也高于技能特效层（P2-C15：队友特效不能把预警完全盖住；地面预警 GroundWarning 同画在预警层）", () => {
    const world = new Container();
    const layers = makeLayers(world);
    expect(world.children.indexOf(layers.telegraph)).toBeGreaterThan(world.children.indexOf(layers.fx));
  });

  // 总指挥 2026-12-26：头顶名字压在红色预警下看不清。名字与血条画在预警之上的名字层，身体仍在预警之下。
  it("名字层高于预警层、低于调试层，是只改绘制顺序的渲染层", () => {
    const world = new Container();
    const layers = makeLayers(world);
    const index = (c: Container): number => world.children.indexOf(c);
    expect(index(layers.labels)).toBeGreaterThan(index(layers.telegraph));
    expect(index(layers.labels)).toBeLessThan(index(layers.debug));
    expect(layers.labels).toBeInstanceOf(RenderLayer);
  });

  it("子节点顺序与声明的 LAYER_ORDER 一致", () => {
    const world = new Container();
    makeLayers(world);
    expect(world.children.map((c) => c.label)).toEqual([...LAYER_ORDER]);
  });
});
