// 序列帧图集帧表（docs/architecture/assets.md §4）→ 播放用的动作帧表。格子、锚点、比例、动作列与时长全从帧表读。
import { describe, expect, it } from "vitest";
import { atlasToSpriteFile, isAtlasTable, parseAtlasTable } from "./atlas-sprite";
import fxConfig from "../fx/fx-config.json";
import { createUnitAnims } from "../scene/unit-anims";
import { directionRow, frameIndex, runCycleFloorMs, runCycleMs } from "./flare-sprite";
import config from "../render-config.json";

const TABLE = {
  id: "MON_M101_DEFAULT_SPRITE_V001",
  image: "MON_M101_DEFAULT_SPRITE_V001.ab12cd34.webp",
  cell: [224, 192],
  anchor: [112, 164],
  scale: 0.73,
  directions: ["S", "SW", "W", "NW", "N", "NE", "E", "SE"],
  actions: {
    idle: { first: 0, frames: 4, ms: 1200, loop: true },
    walk: { first: 4, frames: 8, ms: 800, loop: true, stride_m: 1.3 },
    attack: { first: 12, frames: 6, ms: 600, loop: false, hit_frame: 3 },
    hit: { first: 18, frames: 2, ms: 250, loop: false },
    death: { first: 20, frames: 4, ms: 800, loop: false },
  },
};

describe("识别与校验", () => {
  it("有 cell 与 directions 的是图集帧表；Flare 帧表不是", () => {
    expect(isAtlasTable(TABLE)).toBe(true);
    expect(isAtlasTable({ images: ["a.png"], actions: {} })).toBe(false);
  });

  it("缺 idle、方向不是 8 个、动作列越界都拒绝", () => {
    const noIdle = Object.fromEntries(Object.entries(TABLE.actions).filter(([n]) => n !== "idle"));
    expect(() => parseAtlasTable({ ...TABLE, actions: noIdle })).toThrow(/idle/u);
    expect(() => parseAtlasTable({ ...TABLE, directions: ["S"] })).toThrow(/directions/u);
    expect(() => parseAtlasTable({ ...TABLE, actions: { ...TABLE.actions, hit: { first: 1, frames: 0, ms: 100, loop: false } } })).toThrow(/hit/u);
    expect(() => parseAtlasTable({ ...TABLE, actions: { ...TABLE.actions, attack: { ...TABLE.actions.attack, hit_frame: 6 } } })).toThrow(/hit_frame/u);
    expect(() => parseAtlasTable({ ...TABLE, image: "../x.webp" })).toThrow(/image/u);
  });
});

describe("换成播放帧表", () => {
  const { file, scale } = atlasToSpriteFile(parseAtlasTable(TABLE));

  it("图片与比例取自帧表", () => {
    expect(file.images).toEqual([TABLE.image]);
    expect(scale).toBe(0.73);
  });

  it("动作名：idle→站立、walk→跑动、attack→挥砍、hit→受击、death→死亡；循环与时长照帧表", () => {
    expect(Object.keys(file.actions).sort()).toEqual(["die", "hit", "run", "stance", "swing"]);
    expect(file.actions["stance"]).toMatchObject({ durationMs: 1200, loop: "looped" });
    expect(file.actions["swing"]).toMatchObject({ durationMs: 600, loop: "play_once", hitFrame: 3 });
    expect(file.actions["swing"]?.frames).toHaveLength(6);
    expect(file.actions["die"]).toMatchObject({ loop: "play_once" });
  });

  it("帧位置：列 = first + 帧号，行按 directions 找屏幕方向，锚点取帧表", () => {
    const east = directionRow({ x: 1, y: 0 });
    expect(file.actions["swing"]?.frames[2]?.[east]).toEqual([14 * 224, 6 * 192, 224, 192, 112, 164]);
    const south = directionRow({ x: 0, y: 1 });
    expect(file.actions["stance"]?.frames[0]?.[south]).toEqual([0, 0, 224, 192, 112, 164]);
    const northWest = directionRow({ x: -1, y: -1 });
    expect(file.actions["run"]?.frames[0]?.[northWest]?.[1]).toBe(3 * 192);
  });

  it("方向顺序不同的帧表照样对上", () => {
    const flipped = atlasToSpriteFile(parseAtlasTable({ ...TABLE, directions: ["N", "NE", "E", "SE", "S", "SW", "W", "NW"] })).file;
    expect(flipped.actions["stance"]?.frames[0]?.[directionRow({ x: 0, y: 1 })]?.[1]).toBe(4 * 192);
  });

  it("缺的动作不生成（播放时退回站立）", () => {
    const rest = { idle: TABLE.actions.idle, walk: TABLE.actions.walk };
    const f = atlasToSpriteFile(parseAtlasTable({ ...TABLE, actions: rest })).file;
    expect(Object.keys(f.actions).sort()).toEqual(["run", "stance"]);
  });

  it("有 run 时跑动用 run，没有用 walk", () => {
    const f = atlasToSpriteFile(parseAtlasTable({ ...TABLE, actions: { ...TABLE.actions, run: { first: 24, frames: 8, ms: 600, loop: true, stride_m: 3 } } })).file;
    expect(f.actions["run"]?.frames[0]?.[0]?.[0]).toBe(24 * 224);
  });

  it("给了移动速度且帧表有 stride_m：跑动周期按步距算（不滑步）；strideM 可覆盖", () => {
    const t = parseAtlasTable(TABLE);
    expect(atlasToSpriteFile(t, { moveSpeedMmPerS: 5000 }).file.actions["run"]?.durationMs).toBe(260);
    expect(atlasToSpriteFile(t, { moveSpeedMmPerS: 5000, strideM: 3 }).file.actions["run"]?.durationMs).toBe(600);
    expect(atlasToSpriteFile(t).file.actions["run"]?.durationMs).toBe(800);
  });

  it("循环动作按时长取帧", () => {
    const run = file.actions["run"];
    if (run === undefined) throw new Error("no run");
    expect(frameIndex(run, 100)).toBe(1);
  });
});

describe("受击与死亡在世界里的取帧（总指挥 2026-12-16 验收）", () => {
  const { file } = atlasToSpriteFile(parseAtlasTable(TABLE));
  const die = file.actions["die"];
  const hit = file.actions["hit"];

  it("death 映射成 die、播一次：播完停在最后一帧（躺地），不回到第一帧也不循环", () => {
    if (die === undefined) throw new Error("no die");
    expect(die.loop).toBe("play_once");
    expect([0, 250, 500, 750].map((t) => frameIndex(die, t))).toEqual([0, 1, 2, 3]);
    expect([800, 5_000, 600_000].map((t) => frameIndex(die, t))).toEqual([3, 3, 3]);
  });

  it("hit 映射成 hit：两帧在受击窗口（fx-config actions.hitMs）内都能看到", () => {
    if (hit === undefined) throw new Error("no hit");
    expect(frameIndex(hit, 0)).toBe(0);
    expect(frameIndex(hit, fxConfig.actions.hitMs - 1)).toBe(1);
  });
});

describe("单位死亡后一直播 die（不回站立）", () => {
  it("活转死后，无论过多久、是否在移动，动作都是 die 且按死亡时刻计时", () => {
    const anims = createUnitAnims();
    anims.life(7n, true, 0);
    anims.life(7n, false, 1000);
    for (const now of [1000, 1800, 60_000]) {
      expect(anims.frameOf(7n, now, true)).toMatchObject({ action: "die", mode: "clock", elapsedMs: now - 1000 });
    }
  });
});

describe("走路步频按单位实际移速（不打滑，主角定稿接入）", () => {
  it("帧表有 stride_m 时跑动动作带上步距，供播放时按实际移速换周期", () => {
    const run = atlasToSpriteFile(parseAtlasTable(TABLE)).file.actions["run"];
    expect(run?.strideM).toBe(1.3);
    expect(atlasToSpriteFile(parseAtlasTable({ ...TABLE, actions: { ...TABLE.actions, walk: { first: 4, frames: 8, ms: 800, loop: true } } })).file.actions["run"]?.strideM).toBeUndefined();
  });

  it("周期 = 步距 ÷ 移速；没有步距或没在动时用帧表时长", () => {
    const run = atlasToSpriteFile(parseAtlasTable(TABLE)).file.actions["run"];
    if (run === undefined) throw new Error("no run");
    expect(runCycleMs(run, 5200, undefined, 0)).toBe(250);
    expect(runCycleMs(run, 2600, undefined, 0)).toBe(500);
    expect(runCycleMs(run, 0)).toBe(run.durationMs);
    expect(runCycleMs({ ...run, strideM: undefined }, 5200)).toBe(run.durationMs);
  });

  it("跑动周期下限只给玩家（总指挥 2026-12-17：主角 5 m/s 用走路帧周期 220 ms 换脚抽搐；怪物照步距算不打滑）", () => {
    const run = atlasToSpriteFile(parseAtlasTable(TABLE)).file.actions["run"];
    if (run === undefined) throw new Error("no run");
    expect(config.runCycleMinMs.player).toBeGreaterThanOrEqual(600);
    expect(runCycleFloorMs("player")).toBe(config.runCycleMinMs.player);
    expect(runCycleFloorMs("monster")).toBe(0);
    expect(runCycleFloorMs("npc")).toBe(0);
    expect(runCycleMs(run, 5000, undefined, runCycleFloorMs("player"))).toBe(config.runCycleMinMs.player);
    expect(runCycleMs(run, 3000)).toBe(433);
    expect(runCycleMs(run, 1000, undefined, runCycleFloorMs("player"))).toBe(1300);
  });

  it("可临时覆盖步距（验收页目测调步距用）", () => {
    const run = atlasToSpriteFile(parseAtlasTable(TABLE)).file.actions["run"];
    if (run === undefined) throw new Error("no run");
    expect(runCycleMs(run, 3000, 0.9, 0)).toBe(300);
    expect(runCycleMs({ ...run, strideM: undefined }, 3000, 0.9, 0)).toBe(300);
  });
});

// 九尾狐王 M108（总指挥 2026-12-29）：帧表多了 attack_phantom、attack_field 两个招式动作，按原名生成播放动作。
describe("招式专用动作 attack_*", () => {
  const withMoves = { ...TABLE, actions: { ...TABLE.actions, attack_phantom: { first: 24, frames: 6, ms: 700, loop: false, hit_frame: 3 }, extra: { first: 30, frames: 2, ms: 300, loop: true } } };
  it("attack_ 开头的动作按原名生成，列号、命中帧、只播一次照帧表", () => {
    const { file } = atlasToSpriteFile(parseAtlasTable(withMoves));
    const a = file.actions["attack_phantom"];
    expect(a?.frames.length).toBe(6);
    expect(a?.frames[0]?.[0]?.[0]).toBe(24 * 224);
    expect(a?.hitFrame).toBe(3);
    expect(a?.loop).toBe("play_once");
  });
  it("其余不认识的动作名不生成", () => {
    expect(atlasToSpriteFile(parseAtlasTable(withMoves)).file.actions["extra"]).toBeUndefined();
  });
});
