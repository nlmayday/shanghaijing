import { describe, expect, it } from "vitest";
import { parseAnimation, parseDuration } from "./animation.ts";

const goblin = `
#flare_sprite_packer_input=1 2 3

image=images/enemies/goblin.png

[stance]
frames=2
duration=800ms
type=back_forth
frame=0,0,10,20,30,40,5,6
frame=0,1,11,21,31,41,7,8
frame=1,0,12,22,32,42,9,10
frame=1,1,13,23,33,43,11,12

[die]
frames=1
duration=1s
type=play_once
active_frame=0
frame=0,0,1,2,3,4,5,6
frame=0,1,7,8,9,10,11,12
`;

describe("parseDuration", () => {
  it.each([
    ["800ms", 800],
    ["1s", 1000],
    ["0.5s", 500],
    ["66ms", 66],
  ])("reads %s", (text, want) => {
    expect(parseDuration(text)).toBe(want);
  });

  it.each(["", "fast", "12", "-5ms", "1m"])("rejects %j", (text) => {
    expect(() => parseDuration(text)).toThrow();
  });
});

describe("parseAnimation", () => {
  it("reads the image and every action", () => {
    const anim = parseAnimation(goblin, "goblin.txt");
    expect(anim.images).toEqual({ "": "images/enemies/goblin.png" });
    expect(anim.include).toBeNull();
    expect(anim.tint).toBeNull();
    expect(Object.keys(anim.actions)).toEqual(["stance", "die"]);
  });

  it("orders frames by index, then by direction", () => {
    const stance = parseAnimation(goblin, "goblin.txt").actions.stance;
    expect(stance).toMatchObject({ durationMs: 800, loop: "back_forth", sheet: "" });
    expect(stance?.frames).toEqual([
      [
        [10, 20, 30, 40, 5, 6],
        [11, 21, 31, 41, 7, 8],
      ],
      [
        [12, 22, 32, 42, 9, 10],
        [13, 23, 33, 43, 11, 12],
      ],
    ]);
  });

  it("converts seconds and keeps the loop type", () => {
    const die = parseAnimation(goblin, "goblin.txt").actions.die;
    expect(die).toMatchObject({ durationMs: 1000, loop: "play_once" });
    expect(die?.frames).toHaveLength(1);
  });

  it("reads sprites split over several named sheets", () => {
    const text = [
      "image=images/minotaur_stance.png,stance",
      "image=images/minotaur_die.png,die",
      "[stance]\nframes=1\nduration=1s\ntype=looped\nframe=0,0,0,1092,157,248,76,227,stance",
      "[critdie]\nframes=1\nduration=1s\ntype=play_once\nframe=0,0,1,2,3,4,5,6,die",
    ].join("\n");
    const anim = parseAnimation(text, "minotaur.txt");
    expect(anim.images).toEqual({ stance: "images/minotaur_stance.png", die: "images/minotaur_die.png" });
    expect(anim.actions.stance?.sheet).toBe("stance");
    expect(anim.actions.stance?.frames[0]?.[0]).toEqual([0, 1092, 157, 248, 76, 227]);
    // An action may use a sheet named after a different action.
    expect(anim.actions.critdie?.sheet).toBe("die");
  });

  it("reads a tinted variant that includes another definition", () => {
    const anim = parseAnimation("color_mod=223,223,255\n\nINCLUDE animations/enemies/zombie.txt\n", "frozen.txt");
    expect(anim.include).toBe("animations/enemies/zombie.txt");
    expect(anim.tint).toEqual([223, 223, 255]);
    expect(anim.images).toEqual({});
    expect(anim.actions).toEqual({});
  });

  it.each([
    ["a frame before any action", "image=a.png\nframe=0,0,1,2,3,4,5,6\n", "outside"],
    ["a frame with too few numbers", "[a]\nframes=1\nduration=1s\ntype=looped\nframe=0,0,1,2\n", "frame"],
    ["a frame that is not numeric", "[a]\nframes=1\nduration=1s\ntype=looped\nframe=0,0,x,2,3,4,5,6\n", "frame"],
    ["a negative rectangle", "[a]\nframes=1\nduration=1s\ntype=looped\nframe=0,0,-1,2,3,4,5,6\n", "frame"],
    ["an unknown loop type", "[a]\nframes=1\nduration=1s\ntype=sideways\nframe=0,0,1,2,3,4,5,6\n", "type"],
    ["a missing frame", "[a]\nframes=2\nduration=1s\ntype=looped\nframe=0,0,1,2,3,4,5,6\n", "frames"],
    ["uneven direction counts", "[a]\nframes=2\nduration=1s\ntype=looped\nframe=0,0,1,2,3,4,5,6\nframe=0,1,1,2,3,4,5,6\nframe=1,0,1,2,3,4,5,6\n", "direction"],
    ["a bad tint", "color_mod=300,0,0\n", "color_mod"],
    ["one action spread over two sheets", "image=a.png,a\nimage=b.png,b\n[x]\nframes=2\nduration=1s\ntype=looped\nframe=0,0,1,2,3,4,5,6,a\nframe=1,0,1,2,3,4,5,6,b\n", "sheet"],
    ["a frame naming an unknown sheet", "image=a.png,a\n[x]\nframes=1\nduration=1s\ntype=looped\nframe=0,0,1,2,3,4,5,6,zzz\n", "sheet"],
  ])("rejects %s", (_name, text, want) => {
    expect(() => parseAnimation(text, "bad.txt")).toThrow(want);
  });

  it("names the file and line in errors", () => {
    expect(() => parseAnimation("[a]\nframes=1\nduration=1s\ntype=looped\nframe=oops\n", "x/y.txt")).toThrow("x/y.txt:5");
  });
});
