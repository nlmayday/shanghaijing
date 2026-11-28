import { describe, expect, it } from "vitest";
import type { FrameRect } from "./flare/animation.ts";
import { regroup } from "./regroup.ts";
import type { SpriteAction, SpriteFile } from "./sprites.ts";

/** An action whose eight directions all show the same rectangle of a sheet. */
function action(image: number, rect: FrameRect, frames = 1): SpriteAction {
  return {
    image,
    durationMs: 100,
    loop: "looped",
    frames: Array.from({ length: frames }, (_, f) =>
      Array.from({ length: 8 }, (_, d) => [rect[0] + f * rect[2], rect[1] + d * 0, rect[2], rect[3], rect[4], rect[5]] as const),
    ),
  };
}

const monster: SpriteFile = {
  images: ["goblin.webp"],
  tint: null,
  actions: {
    stance: action(0, [0, 0, 10, 20, 5, 18], 2),
    run: action(0, [0, 20, 10, 20, 5, 18], 2),
    swing: action(0, [0, 40, 12, 20, 6, 18], 2),
    hit: action(0, [0, 60, 10, 20, 5, 18]),
    die: action(0, [0, 80, 14, 10, 7, 8], 2),
    critdie: action(0, [0, 90, 14, 10, 7, 8]),
    cast: action(0, [0, 100, 10, 20, 5, 18]),
    block: action(0, [0, 120, 10, 20, 5, 18]),
  },
};

describe("regroup", () => {
  it("puts the actions a monster needs on sight in one sheet and the rest in others", () => {
    const { file, sheets } = regroup(monster, "goblin", 4096);
    expect(sheets.map((s) => s.name)).toEqual(["goblin_move.webp", "goblin_swing.webp", "goblin_hit.webp", "goblin_cast.webp"]);
    expect(file.images).toEqual(sheets.map((s) => s.name));
    const sheetOf = (name: string): string => file.images[file.actions[name]?.image ?? -1] ?? "";
    expect(sheetOf("stance")).toBe("goblin_move.webp");
    expect(sheetOf("run")).toBe("goblin_move.webp");
    expect(sheetOf("swing")).toBe("goblin_swing.webp");
    expect(sheetOf("die")).toBe("goblin_hit.webp");
    expect(sheetOf("critdie")).toBe("goblin_hit.webp");
    expect(sheetOf("block")).toBe("goblin_cast.webp");
    expect(file.tint).toBeNull();
  });

  it("copies each distinct rectangle once and points every frame at its new place", () => {
    const { file, sheets } = regroup(monster, "goblin", 4096);
    const move = sheets[0];
    if (!move) throw new Error("no sheet");
    // stance and run have two frames each, every direction the same rectangle.
    expect(move.pieces).toHaveLength(4);
    for (const name of ["stance", "run"]) {
      const old = monster.actions[name];
      const now = file.actions[name];
      if (!old || !now) throw new Error(name);
      now.frames.forEach((row, f) =>
        row.forEach((rect, d) => {
          const was = old.frames[f]?.[d];
          if (!was) throw new Error("frame");
          // Same size and anchor, and the piece copied there came from where the frame was.
          expect([rect[2], rect[3], rect[4], rect[5]]).toEqual([was[2], was[3], was[4], was[5]]);
          const piece = move.pieces.find((p) => p.dx === rect[0] && p.dy === rect[1]);
          expect(piece).toMatchObject({ source: 0, sx: was[0], sy: was[1], width: was[2], height: was[3] });
        }),
      );
    }
  });

  it("keeps pieces apart and inside the sheet", () => {
    for (const sheet of regroup(monster, "goblin", 4096).sheets) {
      for (const a of sheet.pieces) {
        expect(a.dx + a.width).toBeLessThanOrEqual(sheet.width);
        expect(a.dy + a.height).toBeLessThanOrEqual(sheet.height);
        for (const b of sheet.pieces) {
          if (a === b) continue;
          const apart = a.dx + a.width < b.dx || b.dx + b.width < a.dx || a.dy + a.height < b.dy || b.dy + b.height < a.dy;
          expect(apart).toBe(true);
        }
      }
    }
  });

  it("leaves empty frames empty", () => {
    const sprite: SpriteFile = {
      images: ["ghost.webp"],
      tint: [1, 2, 3],
      actions: { stance: { ...action(0, [0, 0, 0, 0, 3, 4]) } },
    };
    const { file, sheets } = regroup(sprite, "ghost", 4096);
    expect(sheets).toEqual([]);
    expect(file.actions.stance?.frames[0]?.[0]).toEqual([0, 0, 0, 0, 3, 4]);
    expect(file.tint).toEqual([1, 2, 3]);
  });

  it("puts actions it has no group for in a sheet of their own", () => {
    const sprite: SpriteFile = { images: ["x.webp"], tint: null, actions: { stance: action(0, [0, 0, 4, 4, 0, 0]), dance: action(0, [4, 0, 4, 4, 0, 0]) } };
    expect(regroup(sprite, "x", 4096).sheets.map((s) => s.name)).toEqual(["x_move.webp", "x_other.webp"]);
  });

  it("collects frames from several source sheets", () => {
    const sprite: SpriteFile = {
      images: ["a.webp", "b.webp"],
      tint: null,
      actions: { stance: action(0, [0, 0, 4, 4, 0, 0]), run: action(1, [0, 0, 4, 4, 0, 0]) },
    };
    const [move] = regroup(sprite, "two", 4096).sheets;
    expect(move?.pieces.map((p) => p.source).sort()).toEqual([0, 1]);
  });

  it("splits a group that does not fit into one sheet per action", () => {
    const big: SpriteFile = {
      images: ["boss.webp"],
      tint: null,
      // Each fits a 128-pixel sheet alone; the two together do not.
      actions: { stance: action(0, [0, 0, 100, 100, 0, 0]), run: action(0, [0, 100, 100, 100, 0, 0]) },
    };
    const { file, sheets } = regroup(big, "boss", 128);
    expect(sheets.map((s) => s.name)).toEqual(["boss_move_stance.webp", "boss_move_run.webp"]);
    for (const sheet of sheets) expect(Math.max(sheet.width, sheet.height)).toBeLessThanOrEqual(128);
    expect(file.images[file.actions.run?.image ?? -1]).toBe("boss_move_run.webp");
  });

  it("refuses an action too large for any sheet", () => {
    const huge: SpriteFile = { images: ["h.webp"], tint: null, actions: { stance: action(0, [0, 0, 200, 10, 0, 0]) } };
    expect(() => regroup(huge, "huge", 128)).toThrow(/stance/);
  });
});
