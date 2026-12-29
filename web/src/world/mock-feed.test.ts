import { describe, expect, it } from "vitest";
import { EntityKind } from "../gen/shj/v1/common_types_pb";
import { createMockFeed, dummiesFromHash } from "./mock-feed";
import { parseBakedMap } from "./predict/bake-map";
import { readSampleJson } from "./predict/testing";

const bake = parseBakedMap(readSampleJson("expected.bake.json"));

describe("模拟源：出生点附近刷练功木桩（P1-C19 画面截图用）", () => {
  it("dummies 给定时，出生点 3 米内多出这么多个木桩（实体类型 DUMMY），它们不走动", () => {
    const feed = createMockFeed(bake, 0, { dummies: 2 });
    try {
      const s = feed.store.get();
      const dummies = [...s.entities.values()].filter((e) => e.kind === EntityKind.DUMMY);
      expect(dummies).toHaveLength(2);
      for (const e of dummies) {
        const dx = (e.position.xMm - (s.self?.position.xMm ?? 0)) / 1000;
        const dy = (e.position.yMm - (s.self?.position.yMm ?? 0)) / 1000;
        expect(Math.hypot(dx, dy)).toBeLessThanOrEqual(3);
      }
    } finally {
      feed.dispose();
    }
  });

  it("URL 参数 dummies=N 也能开（开发预览）", () => {
    expect(dummiesFromHash("#/world?units=0&dummies=2")).toBe(2);
    expect(dummiesFromHash("#/world?units=0")).toBe(0);
    expect(dummiesFromHash("#/world?dummies=abc")).toBe(0);
  });
});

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

describe("模拟源：示例数据（HUD 截图与方案 C 对照用，只在开发构建里）", () => {
  it("自身有境界、修为、两三个增益，门派技能 1、2 号已装配并解锁", () => {
    const feed = createMockFeed(bake, 0);
    try {
      const self = feed.store.get().self;
      expect(self?.realmNode).toBeGreaterThan(0);
      expect(self?.cultivation).not.toBeNull();
      expect(self?.effects.length).toBeGreaterThanOrEqual(2);
      expect(self?.effects.length).toBeLessThanOrEqual(3);
      expect(self?.equippedSkillIds.filter((id) => id !== "")).toHaveLength(2);
      for (const id of self?.equippedSkillIds ?? []) expect(self?.unlockedSkillIds).toContain(id);
    } finally {
      feed.dispose();
    }
  });
});

describe("模拟源：开发预览的地面区域（P2-C12，&areas=1）", () => {
  it("areas 打开时进世界的快照就带全部样张区域（四种区域加毒雾与减速并排一对），服务端时钟下都在生效期内", () => {
    const feed = createMockFeed(bake, 0, { areas: true });
    try {
      const s = feed.store.get();
      expect(s.groundAreas.size).toBe(6);
      const now = feed.store.serverUnixMs(performance.now());
      for (const a of s.groundAreas.values()) {
        expect(now).toBeGreaterThanOrEqual(Number(a.startedAtUnixMs) - 50);
        expect(now).toBeLessThan(Number(a.expiresAtUnixMs));
      }
    } finally {
      feed.dispose();
    }
  });

  it("不打开时没有区域", () => {
    const feed = createMockFeed(bake, 0);
    try {
      expect(feed.store.get().groundAreas.size).toBe(0);
    } finally {
      feed.dispose();
    }
  });
});

