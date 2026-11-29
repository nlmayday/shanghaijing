import { Container } from "pixi.js";
import { describe, expect, it } from "vitest";
import { LAYER_ORDER, makeLayers } from "./world-scene";

describe("世界图层顺序", () => {
  it("预警层高于单位（角色、怪物）与伤害数字层", () => {
    const world = new Container();
    const layers = makeLayers(world);
    const index = (c: Container): number => world.children.indexOf(c);
    expect(index(layers.telegraph)).toBeGreaterThan(index(layers.units));
    expect(index(layers.telegraph)).toBeGreaterThan(index(layers.damage));
    expect(index(layers.damage)).toBeGreaterThan(index(layers.units));
  });

  it("子节点顺序与声明的 LAYER_ORDER 一致", () => {
    const world = new Container();
    makeLayers(world);
    expect(world.children.map((c) => c.label)).toEqual([...LAYER_ORDER]);
  });
});
