import { describe, expect, it } from "vitest";
import { DIRECTION_INDEX, parseHeroLayers, parseItemSlots } from "./layers.ts";

describe("parseHeroLayers", () => {
  const text = `
# comment
layer=SW,main,feet,legs,hands,chest,off,head
layer=W,main,feet,legs,hands,chest,off,head
layer=NW,main,feet,legs,hands,chest,off,head
layer=N,feet,legs,hands,chest,off,head,main
layer=NE,feet,legs,hands,chest,off,head,main
layer=E,feet,legs,hands,chest,off,head,main
layer=SE,feet,legs,hands,main,chest,head,off
layer=S,main,feet,legs,hands,chest,head,off
`;

  it("returns draw order indexed by sprite sheet row", () => {
    const order = parseHeroLayers(text, "hero_layers.txt");
    expect(order).toHaveLength(8);
    // The file lists rows 0..7 in order, labelled SW, W, NW, N, NE, E, SE, S.
    expect(order[0]).toEqual(["main", "feet", "legs", "hands", "chest", "off", "head"]);
    expect(order[3]).toEqual(["feet", "legs", "hands", "chest", "off", "head", "main"]);
    expect(order[5]?.at(-1)).toBe("main");
    expect(order[6]).toEqual(["feet", "legs", "hands", "main", "chest", "head", "off"]);
    expect(order[7]).toEqual(["main", "feet", "legs", "hands", "chest", "head", "off"]);
  });

  it("numbers rows by Flare's grid compass, where row 0 is south-west", () => {
    // Flare names a row by the map direction the sprite faces. On screen
    // the map is turned 45 degrees, so row 0 (map south-west) looks west.
    expect(DIRECTION_INDEX).toEqual({ SW: 0, W: 1, NW: 2, N: 3, NE: 4, E: 5, SE: 6, S: 7 });
  });

  it("does not depend on the order of the lines", () => {
    const shuffled = text.trim().split("\n").reverse().join("\n");
    expect(parseHeroLayers(shuffled, "hero_layers.txt")).toEqual(parseHeroLayers(text, "hero_layers.txt"));
  });

  it.each([
    ["an unknown direction", "layer=UP,main\n", "direction"],
    ["a missing direction", "layer=N,main\n", "missing"],
    ["a repeated direction", `${text}layer=N,main\n`, "twice"],
  ])("rejects %s", (_name, bad, want) => {
    expect(() => parseHeroLayers(bad, "bad.txt")).toThrow(want);
  });
});

describe("parseItemSlots", () => {
  it("maps each equipment graphic to the body slot it covers", () => {
    const items = `
[item]
id=1
name=Chain Cuirass
item_type=chest
gfx=chain_cuirass

[item]
id=2
item_type=main
gfx=longsword

[item]
id=3
name=Potion
item_type=consumable
`;
    expect(parseItemSlots([items])).toEqual({ chain_cuirass: "chest", longsword: "main" });
  });

  it("merges several files and ignores slots that are not drawn", () => {
    const a = "[item]\nitem_type=head\ngfx=leather_hood\n";
    const b = "[item]\nitem_type=ring\ngfx=ring_of_x\n[item]\nitem_type=off\ngfx=buckler\n";
    expect(parseItemSlots([a, b])).toEqual({ leather_hood: "head", buckler: "off" });
  });

  it("rejects a graphic claimed by two different slots", () => {
    const text = "[item]\nitem_type=head\ngfx=thing\n[item]\nitem_type=feet\ngfx=thing\n";
    expect(() => parseItemSlots([text])).toThrow("thing");
  });
});
