import { describe, expect, it } from "vitest";
import config from "../render-config.json";
import { groundCell, groundDecor, hash2, valueNoise } from "./ground-noise";

const g = config.ground;

describe("程序化地面：按坐标哈希，确定性", () => {
  it("同一坐标同一种子永远同一结果，种子不同结果不同", () => {
    expect(hash2(12, -7, 1)).toBe(hash2(12, -7, 1));
    expect(hash2(12, -7, 1)).not.toBe(hash2(12, -7, 2));
    expect(groundCell(30, 41)).toEqual(groundCell(30, 41));
    expect(groundDecor(30, 41)).toEqual(groundDecor(30, 41));
  });

  it("哈希与噪声都在 [0,1) 内，噪声相邻点连续（斑块而不是雪花）", () => {
    for (let i = 0; i < 200; i += 1) {
      const h = hash2(i, i * 3, 9);
      expect(h).toBeGreaterThanOrEqual(0);
      expect(h).toBeLessThan(1);
      const n = valueNoise(i * 0.37, i * 0.11, 8, 9);
      expect(n).toBeGreaterThanOrEqual(0);
      expect(n).toBeLessThan(1);
      expect(Math.abs(valueNoise(i * 0.37 + 0.2, i * 0.11, 8, 9) - n)).toBeLessThan(0.2);
    }
  });

  it("一片区域里明暗有变化、有泥地带、有零星点缀，点缀只占少数", () => {
    const tones = new Set<number>();
    let dirt = 0;
    let decor = 0;
    const kinds = new Set<string>();
    const N = 80;
    for (let x = 0; x < N; x += 1) {
      for (let y = 0; y < N; y += 1) {
        const c = groundCell(x, y);
        tones.add(c.tone);
        if (c.dirt) dirt += 1;
        const d = groundDecor(x, y);
        if (d) {
          decor += 1;
          kinds.add(d.kind);
        }
      }
    }
    expect(tones.size).toBeGreaterThanOrEqual(3);
    expect(dirt).toBeGreaterThan(0);
    expect(dirt).toBeLessThan(N * N * 0.4);
    expect(decor).toBeGreaterThan(0);
    expect(decor).toBeLessThan(N * N * g.decorChance * 2);
    expect([...kinds].sort()).toEqual(["pebble", "tuft"]);
  });

  it("点缀在格内的偏移在 0 到 1 之间", () => {
    for (let x = 0; x < 60; x += 1) {
      const d = groundDecor(x, 7);
      if (!d) continue;
      expect(d.ox).toBeGreaterThanOrEqual(0);
      expect(d.ox).toBeLessThan(1);
      expect(d.oy).toBeGreaterThanOrEqual(0);
      expect(d.oy).toBeLessThan(1);
    }
  });
});
