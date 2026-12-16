// 精灵验收页（#/dev/sprites?id=<资源 ID>）的纯函数：一个精灵 8 个方向 × 待机、走路、攻击，走世界里同一套取帧代码。
import { describe, expect, it } from "vitest";
import { directionRow } from "../../world/sprites/flare-sprite";
import { DEATH_LOOP_MS, HIT_LOOP_MS, PREVIEW_DIRECTIONS, PREVIEW_ROWS, previewFrame, previewIdsFrom } from "./sprite-preview";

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
