import { describe, expect, it } from "vitest";
import { artRectOf, regionArtOf } from "./region-art";

// 手绘区域底图（总指挥 2026-12-29）：与 tools/regionmap 导出的布局参考图同一套坐标——8 像素一米、北在上、
// 地图原点（西北角）在图上 (48,48) 像素；图下方多出的图例带不属于地图。
describe("区域地图底图", () => {
  it("有底图的图给资源 ID 与坐标；没有的为 null（照旧画色块）", () => {
    expect(regionArtOf("w01")?.id).toBe("ENV_W01_REGIONMAP_ART_V001");
    expect(regionArtOf("w02")?.id).toBe("ENV_W02_REGIONMAP_ART_V001");
    expect(regionArtOf("w03")?.id).toBe("ENV_W03_REGIONMAP_ART_V001");
    expect(regionArtOf("town01")?.id).toBe("ENV_TOWN01_REGIONMAP_ART_V001");
    expect(regionArtOf("w04")).toBeNull();
    expect(regionArtOf("nope")).toBeNull();
  });

  it("底图在小地图坐标（米，y 向下、0 在北边）里的位置：左上角退到负的边距，宽高 = 像素 ÷ 每米像素", () => {
    const w01 = regionArtOf("w01");
    expect(w01).not.toBeNull();
    expect(artRectOf(w01!)).toEqual({ x: -6, y: -6, width: 232, height: 247 });
  });

  it("山海城 160 米见方：1376×1496 像素的图换算成 172×187 米，左上角同样退 6 米", () => {
    const town = regionArtOf("town01");
    expect(town).not.toBeNull();
    expect(artRectOf(town!)).toEqual({ x: -6, y: -6, width: 172, height: 187 });
  });
});
