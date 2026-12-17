// 精灵验收页（#/dev/sprites?id=<资源 ID>）的纯函数：一个精灵 8 个方向 × 待机、走路、攻击，走世界里同一套取帧代码。
import { describe, expect, it } from "vitest";
import { directionRow } from "../../world/sprites/flare-sprite";
import { DEATH_LOOP_MS, HIT_LOOP_MS, PREVIEW_DIRECTIONS, PREVIEW_ROWS, previewFrame, previewDirsFrom, previewIdsFrom, previewTuningFrom, walkOffsetPx } from "./sprite-preview";

describe("参数", () => {
  it("id= 可给多个（逗号分隔）；不是资源 ID 的丢掉；没给时用狐灵、山魈、青丘妖卫", () => {
    expect(previewIdsFrom("#/dev/sprites?id=MON_M101_DEFAULT_SPRITE_V001")).toEqual(["MON_M101_DEFAULT_SPRITE_V001"]);
    expect(previewIdsFrom("#/dev/sprites?id=MON_M101_DEFAULT_SPRITE_V001,bad,MON_M102_DEFAULT_SPRITE_V001")).toEqual(["MON_M101_DEFAULT_SPRITE_V001", "MON_M102_DEFAULT_SPRITE_V001"]);
    expect(previewIdsFrom("#/dev/sprites")).toEqual(["MON_M101_DEFAULT_SPRITE_V001", "MON_M102_DEFAULT_SPRITE_V001", "MON_M104_DEFAULT_SPRITE_V001"]);
  });
});

describe("8 个方向按帧表顺序排：S、SW、W、NW、N、NE、E、SE", () => {
  it("每个屏幕方向落到对应的方向行", () => {
    expect(PREVIEW_DIRECTIONS.map((d) => d.name)).toEqual(["S", "SW", "W", "NW", "N", "NE", "E", "SE"]);
    expect(PREVIEW_DIRECTIONS.map((d) => directionRow(d.dir))).toEqual([6, 7, 0, 1, 2, 3, 4, 5]);
  });
});

describe("五行动作", () => {
  it("待机、走路按时钟播；攻击按出招进度循环（同出招时间线，含 hit_frame 对齐）", () => {
    expect(PREVIEW_ROWS).toEqual(["idle", "walk", "attack", "hit", "death"]);
    expect(previewFrame("idle", 500)).toMatchObject({ action: "stance", mode: "clock", elapsedMs: 500 });
    expect(previewFrame("walk", 500)).toMatchObject({ action: "run", mode: "clock", elapsedMs: 500 });
    expect(previewFrame("attack", 0)).toMatchObject({ action: "swing", mode: "progress", progress: 0 });
    expect(previewFrame("attack", 600)).toMatchObject({ action: "swing", mode: "progress", progress: 0.5 });
    expect(previewFrame("attack", 1200 + 300)).toMatchObject({ progress: 0.25 });
  });
});

describe("受击与死亡单独循环演示", () => {
  it("受击按时钟从头播，每 HIT_LOOP_MS 重来一次", () => {
    expect(previewFrame("hit", 100)).toMatchObject({ action: "hit", mode: "clock", elapsedMs: 100 });
    expect(previewFrame("hit", HIT_LOOP_MS + 50)).toMatchObject({ action: "hit", elapsedMs: 50 });
  });

  it("死亡按时钟播完后停在最后一帧（躺地）一段时间，每 DEATH_LOOP_MS 重来", () => {
    expect(previewFrame("death", 300)).toMatchObject({ action: "die", mode: "clock", elapsedMs: 300 });
    expect(previewFrame("death", DEATH_LOOP_MS + 10)).toMatchObject({ action: "die", elapsedMs: 10 });
    expect(DEATH_LOOP_MS).toBeGreaterThanOrEqual(2000);
  });
});

describe("走路步距目测（&stride=、&speed=，总指挥 2026-12-16：狐灵、山魈按实际移速调到脚不打滑）", () => {
  it("没给参数时不调；给了任一个就进入调步距模式，移速默认 3000 毫米/秒；不合法的值忽略", () => {
    expect(previewTuningFrom("#/dev/sprites")).toBeNull();
    expect(previewTuningFrom("#/dev/sprites?stride=1.2")).toEqual({ strideM: 1.2, speedMmPerS: 3000, minCycleMs: null });
    expect(previewTuningFrom("#/dev/sprites?speed=4500")).toEqual({ strideM: null, speedMmPerS: 4500, minCycleMs: null });
    expect(previewTuningFrom("#/dev/sprites?stride=-1&speed=abc")).toEqual({ strideM: null, speedMmPerS: 3000, minCycleMs: null });
    expect(previewTuningFrom("#/dev/sprites?speed=5000&mincycle=500")).toEqual({ strideM: null, speedMmPerS: 5000, minCycleMs: 500 });
  });

  it("走路行带上移速与步距覆盖，供取帧按“步距 ÷ 移速”定周期", () => {
    expect(previewFrame("walk", 100, { strideM: 1.2, speedMmPerS: 3000, minCycleMs: null })).toMatchObject({ action: "run", speedMmPerS: 3000, strideM: 1.2 });
    expect(previewFrame("walk", 100, { strideM: null, speedMmPerS: 3000, minCycleMs: null })).not.toHaveProperty("strideM");
    expect(previewFrame("walk", 100, { strideM: null, speedMmPerS: 5000, minCycleMs: 500 })).toMatchObject({ minCycleMs: 500 });
    expect(previewFrame("walk", 100)).not.toHaveProperty("speedMmPerS");
  });

  it("走路的精灵按移速沿自己的朝向在格子里移动，到边回绕", () => {
    const east = PREVIEW_DIRECTIONS.find((d) => d.name === "E")?.dir ?? { x: 1, y: 0 };
    const south = PREVIEW_DIRECTIONS.find((d) => d.name === "S")?.dir ?? { x: 0, y: 1 };
    const e = walkOffsetPx(east, 3000, 100, 1000);
    expect(e.dx).toBeGreaterThan(0);
    expect(Math.abs(e.dy)).toBeLessThan(1e-6);
    const s = walkOffsetPx(south, 3000, 100, 1000);
    expect(s.dy).toBeGreaterThan(0);
    expect(Math.abs(s.dx)).toBeLessThan(1e-6);
    // 同样时间走的世界距离相同：0.3 米。
    const one = walkOffsetPx(east, 1_000_000, 1, 1000);
    expect(e.dx).toBeCloseTo(one.dx * 0.3, 6);
    for (const t of [0, 1234, 99_999]) expect(Math.abs(walkOffsetPx(east, 3000, t, 120).dx)).toBeLessThanOrEqual(60);
  });
});

describe("只看某几个方向（&dir=E,SE，调步距时放大看）", () => {
  it("给了 dir 只留这些方向（保持帧表顺序）；没给或都不认得时 8 个全留", () => {
    expect(previewDirsFrom("#/dev/sprites?dir=E").map((d) => d.name)).toEqual(["E"]);
    expect(previewDirsFrom("#/dev/sprites?dir=se,W").map((d) => d.name)).toEqual(["W", "SE"]);
    expect(previewDirsFrom("#/dev/sprites")).toHaveLength(8);
    expect(previewDirsFrom("#/dev/sprites?dir=Q")).toHaveLength(8);
  });
});
