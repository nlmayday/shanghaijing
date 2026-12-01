import { describe, expect, it } from "vitest";
import { createMockFeed } from "./mock-feed";
import { parseBakedMap } from "./predict/bake-map";
import { readSampleJson } from "./predict/testing";

const bake = parseBakedMap(readSampleJson("expected.bake.json"));

describe("模拟源：怪物放在自己身边（镜头比选截图用）", () => {
  it("aroundSelfM 给定时，怪物都在自己周围这么多米以内", () => {
    const feed = createMockFeed(bake, 6, { aroundSelfM: 8 });
    try {
      const s = feed.store.get();
      const self = s.self;
      expect(self).not.toBeNull();
      const others = [...s.entities.values()].filter((e) => e.id !== self?.entityId);
      expect(others.length).toBe(6);
      for (const e of others) {
        const dx = (e.position.xMm - (self?.position.xMm ?? 0)) / 1000;
        const dy = (e.position.yMm - (self?.position.yMm ?? 0)) / 1000;
        expect(Math.hypot(dx, dy)).toBeLessThanOrEqual(8);
      }
    } finally {
      feed.dispose();
    }
  });
});
