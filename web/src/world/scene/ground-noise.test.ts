import { describe, expect, it } from "vitest";
import { PALETTE_KEYS } from "./palette";
import { demoMaterialAt, demoMaterialWithPlaza, GROUND_MATERIALS, groundCell, groundDecor, hash2, materialOf, valueNoise } from "./ground-noise";

describe("程序化地面：按坐标哈希，确定性", () => {
  it("同一坐标同一种子永远同一结果，种子不同结果不同", () => {
    expect(hash2(12, -7, 1)).toBe(hash2(12, -7, 1));
    expect(hash2(12, -7, 1)).not.toBe(hash2(12, -7, 2));
    expect(groundCell(30, 41, "grass")).toEqual(groundCell(30, 41, "grass"));
    expect(groundDecor(30, 41, "grass")).toEqual(groundDecor(30, 41, "grass"));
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

  it("草地一片区域里明暗有变化、有零星小草与碎石，点缀只占少数", () => {
    const colors = new Set<string>();
    let decor = 0;
    const kinds = new Set<string>();
    const N = 80;
    for (let x = 0; x < N; x += 1) {
      for (let y = 0; y < N; y += 1) {
        colors.add(groundCell(x, y, "grass").colorKey);
        const d = groundDecor(x, y, "grass");
        if (d) {
          decor += 1;
          kinds.add(d.kind);
        }
      }
    }
    expect(colors.size).toBeGreaterThanOrEqual(3);
    expect(decor).toBeGreaterThan(0);
    expect(decor).toBeLessThan(N * N * 0.3);
    expect([...kinds].sort()).toEqual(["pebble", "tuft"]);
  });

  it("点缀在格内的偏移在 0 到 1 之间", () => {
    for (let x = 0; x < 60; x += 1) {
      const d = groundDecor(x, 7, "grass");
      if (!d) continue;
      expect(d.ox).toBeGreaterThanOrEqual(0);
      expect(d.ox).toBeLessThan(1);
      expect(d.oy).toBeGreaterThanOrEqual(0);
      expect(d.oy).toBeLessThan(1);
    }
  });
});

describe("按材质画：草地、泥路、石板、浅水各一套配色与纹理", () => {
  const colorsOf = (m: string): Set<string> => {
    const out = new Set<string>();
    for (let x = 0; x < 40; x += 1) for (let y = 0; y < 40; y += 1) out.add(groundCell(x, y, materialOf(m)).colorKey);
    return out;
  };

  it("每种材质的颜色都取自世界调色板（tokens），且材质之间不共用颜色", () => {
    const seen = new Map<string, string>();
    for (const m of GROUND_MATERIALS) {
      for (const key of colorsOf(m)) {
        expect(PALETTE_KEYS as readonly string[]).toContain(key);
        expect(seen.get(key) ?? m, `${key} 被 ${seen.get(key)} 与 ${m} 共用`).toBe(m);
        seen.set(key, m);
      }
    }
  });

  it("石板画缝、泥路不长草、浅水有波纹；不认识的材质名按草地画", () => {
    expect(groundCell(3, 4, "stone").seam).toBe(true);
    expect(groundCell(3, 4, "grass").seam).toBe(false);
    for (let x = 0; x < 80; x += 1) for (let y = 0; y < 20; y += 1) expect(groundDecor(x, y, "dirt")?.kind).not.toBe("tuft");
    const water = Array.from({ length: 400 }, (_, i) => groundDecor(i, 3, "shallow_water")?.kind).filter(Boolean);
    expect(new Set(water)).toEqual(new Set(["ripple"]));
    expect(materialOf("lava")).toBe("grass");
    expect(materialOf("stone")).toBe("stone");
  });

  it("没有烘焙地表数据时的演示分布：确定性，以草地为主，有泥路", () => {
    let dirt = 0;
    let grass = 0;
    for (let x = 0; x < 160; x += 2) {
      for (let y = 0; y < 160; y += 2) {
        const m = demoMaterialAt(x, y);
        expect(m).toBe(demoMaterialAt(x, y));
        if (m === "dirt") dirt += 1;
        if (m === "grass") grass += 1;
      }
    }
    expect(dirt).toBeGreaterThan(0);
    expect(grass).toBeGreaterThan(dirt);
  });

  it("演示分布可以加一块圆形石板地（营地）", () => {
    const at = demoMaterialWithPlaza({ x: 50, y: 50 }, 6);
    expect(at(52, 51)).toBe("stone");
    expect(at(50, 57)).not.toBe("stone");
  });
});
