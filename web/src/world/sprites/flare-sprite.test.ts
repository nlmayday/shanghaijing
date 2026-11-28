import { describe, expect, it } from "vitest";
import { directionRow, frameIndex, parseSpriteFile } from "./flare-sprite";

const SPRITE = {
  images: ["goblin_move.webp"],
  tint: null,
  actions: {
    stance: { image: 0, durationMs: 800, loop: "back_forth", frames: [[[0, 0, 10, 10, 5, 9]], [[10, 0, 10, 10, 5, 9]], [[20, 0, 10, 10, 5, 9]], [[30, 0, 10, 10, 5, 9]]] },
    run: { image: 0, durationMs: 400, loop: "looped", frames: [[[0, 0, 1, 1, 0, 0]], [[0, 0, 1, 1, 0, 0]]] },
    die: { image: 0, durationMs: 300, loop: "play_once", frames: [[[0, 0, 1, 1, 0, 0]], [[0, 0, 1, 1, 0, 0]], [[0, 0, 1, 1, 0, 0]]] },
  },
};

describe("Flare 精灵数据", () => {
  it("解析 tools/assetpack 的帧表", () => {
    const s = parseSpriteFile(SPRITE);
    expect(s.images).toEqual(["goblin_move.webp"]);
    expect(Object.keys(s.actions)).toEqual(["stance", "run", "die"]);
  });

  it("格式不对时拒绝", () => {
    expect(() => parseSpriteFile({ images: [], actions: {} })).toThrow();
    expect(() => parseSpriteFile({ ...SPRITE, actions: { a: { image: 3, durationMs: 1, loop: "looped", frames: [] } } })).toThrow();
  });
});

describe("播到第几帧", () => {
  const s = parseSpriteFile(SPRITE);
  it("循环", () => {
    const run = s.actions["run"];
    if (!run) throw new Error("no run");
    expect([0, 199, 200, 399, 400].map((t) => frameIndex(run, t))).toEqual([0, 0, 1, 1, 0]);
  });

  it("来回", () => {
    const stance = s.actions["stance"];
    if (!stance) throw new Error("no stance");
    // 4 帧来回：0 1 2 3 2 1 0 1 …，一个周期 800 毫秒走完 0→3→0
    const seq = [0, 134, 267, 400, 534, 667, 800].map((t) => frameIndex(stance, t));
    expect(seq).toEqual([0, 1, 2, 3, 2, 1, 0]);
  });

  it("只播一次，停在最后一帧", () => {
    const die = s.actions["die"];
    if (!die) throw new Error("no die");
    expect([0, 100, 200, 299, 5000].map((t) => frameIndex(die, t))).toEqual([0, 1, 2, 2, 2]);
  });
});

describe("朝向到帧表的方向行", () => {
  it("按屏幕方向：左 0、左上 1、上 2、右上 3、右 4、右下 5、下 6、左下 7", () => {
    const cases: [number, number, number][] = [
      [-1, 0, 0],
      [-1, -1, 1],
      [0, -1, 2],
      [1, -1, 3],
      [1, 0, 4],
      [1, 1, 5],
      [0, 1, 6],
      [-1, 1, 7],
    ];
    for (const [x, y, row] of cases) expect(directionRow({ x, y }), `${x},${y}`).toBe(row);
  });

  it("没有方向时面向镜头（下）", () => {
    expect(directionRow({ x: 0, y: 0 })).toBe(6);
  });
});
