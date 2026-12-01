import { describe, expect, it } from "vitest";
import type { BakedGround } from "./bake-types";
import { materialAt } from "./bake-ground";

const ground: BakedGround = {
  defaultMaterial: "grass",
  areas: [{ material: "stone", pointsMm: [[0, 0], [10000, 0], [10000, 10000], [0, 10000]] }],
  paths: [{ material: "dirt", pointsMm: [[5000, 5000], [30000, 5000]], widthMm: 3000 }],
};

describe("某点的地表材质（铺贴顺序 default → areas → paths，后盖前）", () => {
  it("区域外、路线外是默认材质", () => {
    expect(materialAt(ground, 20000, 20000)).toBe("grass");
  });

  it("区域内是区域材质", () => {
    expect(materialAt(ground, 2000, 8000)).toBe("stone");
  });

  it("路线带宽内（离中线不超过半宽）是路线材质，盖在区域之上", () => {
    expect(materialAt(ground, 20000, 6400)).toBe("dirt");
    expect(materialAt(ground, 20000, 6600)).toBe("grass");
    expect(materialAt(ground, 6000, 5000)).toBe("dirt");
  });

  it("路线端点外不延伸（只到线段端点的半宽圆角）", () => {
    expect(materialAt(ground, 32000, 5000)).toBe("grass");
  });
});

describe("按米取材质（给地面来源用）", () => {
  it("米坐标换成毫米后查同一张材质层", async () => {
    const { materialAtMetres } = await import("./bake-ground");
    const at = materialAtMetres(ground);
    expect(at(2, 8)).toBe("stone");
    expect(at(20, 6.4)).toBe("dirt");
    expect(at(20, 20)).toBe("grass");
  });
});
