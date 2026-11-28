import { describe, expect, it } from "vitest";
import whitebox from "./data/whitebox-qh.json";
import { parseWhiteboxMap } from "./map";

const base = () => JSON.parse(JSON.stringify(whitebox)) as Record<string, unknown>;

describe("白盒地图假数据", () => {
  it("本地白盒地图通过格式校验", () => {
    const map = parseWhiteboxMap(whitebox);
    expect(map.unit).toBe("m");
    expect(map.bounds.width).toBeGreaterThan(100);
    expect(map.blockers.length).toBeGreaterThan(0);
  });

  it("单位必须是米", () => {
    expect(() => parseWhiteboxMap({ ...base(), unit: "px" })).toThrow(/unit/u);
  });

  it("出生点在边界外被拒绝", () => {
    expect(() => parseWhiteboxMap({ ...base(), spawn: { x: 999, y: 10 } })).toThrow(/spawn/u);
  });

  it("出生点在阻挡里被拒绝", () => {
    const m = base();
    m["blockers"] = [{ id: "b", polygon: [[0, 0], [60, 0], [60, 60], [0, 60]] }];
    expect(() => parseWhiteboxMap(m)).toThrow(/spawn/u);
  });

  it("阻挡多边形少于三个点或越界被拒绝", () => {
    const m = base();
    m["blockers"] = [{ id: "b", polygon: [[1, 1], [2, 2]] }];
    expect(() => parseWhiteboxMap(m)).toThrow(/polygon/u);
    m["blockers"] = [{ id: "b", polygon: [[1, 1], [2, 2], [500, 2]] }];
    expect(() => parseWhiteboxMap(m)).toThrow(/bounds/u);
  });

  it("镜头系数：地图默认 1，场地可以给，不小于 0.6", () => {
    const map = parseWhiteboxMap(whitebox);
    expect(map.cameraZoom).toBe(1);
    expect(map.zones.some((z) => z.cameraZoom !== undefined && z.cameraZoom < 1)).toBe(true);
    const m = base();
    m["zones"] = [{ id: "z", kind: "boss", x: 10, y: 10, r: 5, cameraZoom: 0.5 }];
    expect(() => parseWhiteboxMap(m)).toThrow(/cameraZoom/u);
    expect(() => parseWhiteboxMap({ ...base(), cameraZoom: 0.59 })).toThrow(/cameraZoom/u);
  });

  it("区域圈的圆心与半径以米计，越界被拒绝", () => {
    const m = base();
    m["zones"] = [{ id: "z", kind: "safe", x: 10, y: 10, r: -1 }];
    expect(() => parseWhiteboxMap(m)).toThrow(/r/u);
  });
});
