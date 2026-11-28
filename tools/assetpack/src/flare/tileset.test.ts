import { describe, expect, it } from "vitest";
import { parseTilesets } from "./tileset.ts";

const defs = `
[tileset]
img=images/tilesets/grass.png
tile=16,1061,2698,192,96,96,48
tile=240,10,20,354,336,162,322

[tileset]
img=images/tilesets/water.png
tile=144,0,0,192,192,96,144
animation=144;0,0,250ms;192,0,250ms;
`;

describe("parseTilesets", () => {
  it("reads every section with its image and tiles", () => {
    const sets = parseTilesets(defs, "grass.txt");
    expect(sets.map((s) => s.image)).toEqual(["images/tilesets/grass.png", "images/tilesets/water.png"]);
    expect(sets[0]?.tiles).toEqual({
      16: [1061, 2698, 192, 96, 96, 48],
      240: [10, 20, 354, 336, 162, 322],
    });
    expect(sets[1]?.tiles[144]).toEqual([0, 0, 192, 192, 96, 144]);
  });

  it("reads tile animations as frame positions with durations", () => {
    const water = parseTilesets(defs, "grass.txt")[1];
    expect(water?.animations).toEqual({
      144: [
        { x: 0, y: 0, durationMs: 250 },
        { x: 192, y: 0, durationMs: 250 },
      ],
    });
  });

  it.each([
    ["a tile before any section", "tile=1,0,0,1,1,0,0\n", "outside"],
    ["a tile before the image", "[tileset]\ntile=1,0,0,1,1,0,0\n", "img"],
    ["a malformed tile", "[tileset]\nimg=a.png\ntile=1,0,0\n", "tile"],
    ["a duplicate id", "[tileset]\nimg=a.png\ntile=1,0,0,1,1,0,0\ntile=1,0,0,1,1,0,0\n", "duplicate"],
    ["a duplicate id across sections", "[tileset]\nimg=a.png\ntile=1,0,0,1,1,0,0\n[tileset]\nimg=b.png\ntile=1,0,0,1,1,0,0\n", "duplicate"],
    ["a malformed animation", "[tileset]\nimg=a.png\ntile=1,0,0,1,1,0,0\nanimation=1;0,0;\n", "animation"],
  ])("rejects %s", (_name, text, want) => {
    expect(() => parseTilesets(text, "bad.txt")).toThrow(want);
  });
});
