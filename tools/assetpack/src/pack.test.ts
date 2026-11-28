import { mkdir, mkdtemp, readFile, rm, stat, utimes, writeFile } from "node:fs/promises";
import { tmpdir } from "node:os";
import { dirname, join } from "node:path";
import sharp from "sharp";
import { afterEach, beforeEach, describe, expect, it } from "vitest";
import { FLARE_PRESENTATION } from "./flare/profile.ts";
import { type PackOptions, buildPack, cleanableOutDir } from "./pack.ts";

let root: string;
let source: string;
let out: string;

async function put(path: string, content: string): Promise<void> {
  await mkdir(dirname(path), { recursive: true });
  await writeFile(path, content);
}

async function putImage(path: string): Promise<void> {
  await mkdir(dirname(path), { recursive: true });
  await sharp({ create: { width: 8, height: 8, channels: 4, background: { r: 200, g: 40, b: 40, alpha: 1 } } })
    .png()
    .toFile(path);
}

function animation(image: string): string {
  const frames = Array.from({ length: 8 }, (_, d) => `frame=0,${d},0,0,4,4,2,3`).join("\n");
  return `image=${image}\n\n[stance]\nframes=1\nduration=800ms\ntype=looped\n${frames}\n`;
}

// The real file: the weapon is behind the body for some facings and in front for others.
const HERO_LAYERS = `
layer=SW,main,feet,legs,hands,chest,off,head
layer=W,main,feet,legs,hands,chest,off,head
layer=NW,main,feet,legs,hands,chest,off,head
layer=N,feet,legs,hands,chest,off,head,main
layer=NE,feet,legs,hands,chest,off,head,main
layer=E,feet,legs,hands,chest,off,head,main
layer=SE,feet,legs,hands,main,chest,head,off
layer=S,main,feet,legs,hands,chest,head,off
`;
const WEAPON_BEHIND = ["main", "feet", "legs", "hands", "chest", "off", "head"];
const WEAPON_IN_FRONT = ["feet", "legs", "hands", "chest", "off", "head", "main"];

/** Stands in for ffmpeg: the "encoded" sound is the source with a marker. */
async function fakeEncode(source: string, target: string): Promise<void> {
  await writeFile(target, `mp3 of ${await readFile(source, "utf8")}`);
}

async function fakeMusic(source: string, target: string): Promise<void> {
  await writeFile(target, `music of ${await readFile(source, "utf8")}`);
}

function options(overrides: Partial<PackOptions> = {}): PackOptions {
  return {
    sourceRoot: source,
    mods: ["core", "campaign"],
    outDir: out,
    commit: "abc123",
    tilesets: ["grassland"],
    quality: 80,
    log: () => undefined,
    encodeSound: fakeEncode,
    encodeMusic: fakeMusic,
    ...overrides,
  };
}

async function readJson(path: string): Promise<unknown> {
  return JSON.parse(await readFile(path, "utf8"));
}

beforeEach(async () => {
  root = await mkdtemp(join(tmpdir(), "assetpack-"));
  source = join(root, "flare");
  out = join(root, "out");
  const core = join(source, "mods", "core");
  const campaign = join(source, "mods", "campaign");

  await put(join(source, "CREDITS.txt"), "Flare Game Credits\n\nArt\n\nSomeone\n");
  await put(join(core, "engine", "hero_layers.txt"), HERO_LAYERS);
  await put(join(core, "items", "base", "items.txt"), "[item]\nitem_type=chest\ngfx=chain_cuirass\n");

  await put(join(core, "animations", "avatar", "male", "chain_cuirass.txt"), animation("images/avatar/male/chain_cuirass.png"));
  await putImage(join(core, "images", "avatar", "male", "chain_cuirass.png"));
  await put(join(core, "animations", "avatar", "female", "chain_cuirass.txt"), animation("images/avatar/female/chain_cuirass.png"));
  await putImage(join(core, "images", "avatar", "female", "chain_cuirass.png"));

  await put(join(core, "animations", "enemies", "zombie.txt"), animation("images/enemies/zombie.png"));
  await putImage(join(core, "images", "enemies", "zombie.png"));
  // The campaign mod adds a tinted variant and overrides nothing else.
  await put(join(campaign, "animations", "enemies", "frozen_zombie.txt"), "color_mod=223,223,255\nINCLUDE animations/enemies/zombie.txt\n");

  // People in towns: one the game uses, one it does not.
  await put(join(core, "animations", "npcs", "wandering_trader.txt"), animation("images/npcs/wandering_trader.png"));
  await putImage(join(core, "images", "npcs", "wandering_trader.png"));
  await put(join(core, "animations", "npcs", "statue_guardian.txt"), animation("images/npcs/statue_guardian.png"));
  await putImage(join(core, "images", "npcs", "statue_guardian.png"));

  await put(
    join(core, "tilesetdefs", "tileset_grassland.txt"),
    "[tileset]\nimg=images/tilesets/tileset_grassland.png\ntile=16,0,0,4,4,2,2\n",
  );
  await putImage(join(core, "images", "tilesets", "tileset_grassland.png"));

  // What an item looks like on the ground, and the sheet of item icons
  // (8x8 pixels with 4-pixel icons: two columns).
  await put(join(core, "animations", "loot", "longsword.txt"), animation("images/loot/longsword.png"));
  await putImage(join(core, "images", "loot", "longsword.png"));
  // Skill effects: one the profile registers, one it does not.
  // Like Flare's quake: three variants in the first three directions only.
  await put(
    join(core, "animations", "powers", "quake.txt"),
    "image=images/powers/quake.png\n\n[power]\nframes=1\nduration=400ms\ntype=play_once\n" +
      [0, 1, 2].map((d) => `frame=0,${d},0,0,4,4,2,3`).join("\n") +
      "\n",
  );
  await putImage(join(core, "images", "powers", "quake.png"));
  await put(join(core, "animations", "powers", "bear_trap.txt"), animation("images/powers/bear_trap.png"));
  await putImage(join(core, "images", "powers", "bear_trap.png"));
  await put(join(core, "engine", "icons.txt"), "icon_set=0,images/icons/icons.png\nicon_set=1024,images/icons/overlay.png\n");
  await put(join(core, "engine", "resolutions.txt"), "icon_size=4\n");
  await putImage(join(core, "images", "icons", "icons.png"));

  // Sound effects: one at the top, one per kept folder, and a folder that
  // is left out. The campaign mod replaces one of them.
  await put(join(core, "soundfx", "level_up.ogg"), "core level up");
  await put(join(core, "soundfx", "enemies", "goblin_hit.ogg"), "core goblin");
  await put(join(campaign, "soundfx", "enemies", "goblin_hit.ogg"), "campaign goblin");
  await put(join(core, "soundfx", "steps", "step_leather1.ogg"), "step");
  await put(join(core, "soundfx", "npcs", "hello.ogg"), "voice");
  await put(join(core, "soundfx", "notes.txt"), "not a sound");
  // Music: the town piece is there, the field piece is not, and a piece
  // the game does not play is left out.
  await put(join(core, "music", "town_theme.ogg"), "town tune");
  await put(join(core, "music", "title_theme.ogg"), "title tune");
});

afterEach(async () => {
  await rm(root, { recursive: true, force: true });
});

describe("cleanableOutDir", () => {
  it("allows cleaning only a pack folder under web/public/packs", () => {
    expect(cleanableOutDir("/repo/web/public/packs/flare")).toBe(true);
    expect(cleanableOutDir("/repo/web/public/packs/flare/")).toBe(true);
    expect(cleanableOutDir("/repo/web/public/packs")).toBe(false);
    expect(cleanableOutDir("/repo/web/public")).toBe(false);
    expect(cleanableOutDir("/tmp/out")).toBe(false);
    expect(cleanableOutDir("/")).toBe(false);
    expect(cleanableOutDir("/repo/web/public/packs/../../src")).toBe(false);
  });
});

describe("buildPack", () => {
  it("writes a manifest describing everything in the pack", async () => {
    await buildPack(options());
    expect(await readJson(join(out, "manifest.json"))).toEqual({
      ...FLARE_PRESENTATION,
      // Only the effects the source has are registered.
      effects: { quake: FLARE_PRESENTATION.effects.quake },
      pack: "flare",
      version: 2,
      license: "CC-BY-SA-3.0",
      source: { name: "Flare: Empyrean Campaign", url: "https://github.com/flareteam/flare-game", commit: "abc123" },
      tile: { width: 192, height: 96 },
      layerOrder: [
        WEAPON_BEHIND,
        WEAPON_BEHIND,
        WEAPON_BEHIND,
        WEAPON_IN_FRONT,
        WEAPON_IN_FRONT,
        WEAPON_IN_FRONT,
        ["feet", "legs", "hands", "main", "chest", "head", "off"],
        ["main", "feet", "legs", "hands", "chest", "head", "off"],
      ],
      slots: { chain_cuirass: "chest" },
      heroes: { male: ["chain_cuirass"], female: ["chain_cuirass"] },
      enemies: ["frozen_zombie", "zombie"],
      npcs: ["wandering_trader"],
      tilesets: ["grassland"],
      loot: ["longsword"],
      icons: { image: "icons.webp", size: 4, columns: 2 },
      sounds: ["level_up", "enemies/goblin_hit", "steps/step_leather1"],
      music: ["town_theme"],
      files: expect.any(Object),
    });
  });

  it("says how its art is meant to be shown, so the game assumes nothing about it", async () => {
    await buildPack(options());
    const manifest = (await readJson(join(out, "manifest.json"))) as Record<string, unknown>;
    expect(manifest).toMatchObject({
      artScale: 0.5,
      directions: { rows: [3, 4, 5, 6, 7, 0, 1, 2], facingCamera: 6, ground: 0 },
      actions: { idle: ["stance"], die: ["die", "critdie"] },
      defaultTileset: "grassland",
      fallbacks: { enemy: "antlion", loot: "pouch" },
    });
  });

  it("lists a content hash for every file the client fetches, so they can be cached for good", async () => {
    const first = (await buildPack(options())).files;
    for (const path of [
      "sprites/enemies/zombie.json",
      "sprites/enemies/zombie_move.webp",
      "sprites/avatar/male/chain_cuirass.json",
      "tilesets/grassland.json",
      "tilesets/tileset_grassland.webp",
      "icons/icons.webp",
      "sounds/level_up.mp3",
      "sounds/enemies/goblin_hit.mp3",
      "music/town_theme.mp3",
    ]) {
      expect(first[path], path).toMatch(/^[0-9a-f]{12}$/);
    }
    // The manifest and the bookkeeping are never cached that way.
    expect(first["manifest.json"]).toBeUndefined();
    expect(first[".build.json"]).toBeUndefined();

    // A changed file gets a new hash; the others keep theirs.
    await put(join(source, "mods", "core", "soundfx", "level_up.ogg"), "a louder level up");
    const second = (await buildPack(options())).files;
    expect(second["sounds/level_up.mp3"]).not.toBe(first["sounds/level_up.mp3"]);
    expect(second["sounds/enemies/goblin_hit.mp3"]).toBe(first["sounds/enemies/goblin_hit.mp3"]);
  });

  it("packs only the town people the game uses, versioned like everything else", async () => {
    const { files } = await buildPack(options());
    const sprite = (await readJson(join(out, "sprites", "npcs", "wandering_trader.json"))) as { images: string[] };
    expect(sprite.images).toEqual(["wandering_trader_move.webp"]);
    expect((await sharp(join(out, "sprites", "npcs", "wandering_trader_move.webp")).metadata()).format).toBe("webp");
    expect(files["sprites/npcs/wandering_trader.json"]).toMatch(/^[0-9a-f]{12}$/);
    expect(files["sprites/npcs/wandering_trader_move.webp"]).toMatch(/^[0-9a-f]{12}$/);
    await expect(stat(join(out, "sprites", "npcs", "statue_guardian.json"))).rejects.toThrow();
    expect(Object.keys(files).some((path) => path.includes("statue_guardian"))).toBe(false);
  });

  it("converts the sound effects, a later mod's copy winning", async () => {
    await buildPack(options());
    expect(await readFile(join(out, "sounds", "level_up.mp3"), "utf8")).toBe("mp3 of core level up");
    expect(await readFile(join(out, "sounds", "enemies", "goblin_hit.mp3"), "utf8")).toBe("mp3 of campaign goblin");
    await expect(stat(join(out, "sounds", "npcs", "hello.mp3"))).rejects.toThrow();
  });

  it("reports a sound that cannot be converted, and leaves no half-written file", async () => {
    const broken = async (): Promise<void> => {
      throw new Error("encoder exploded");
    };
    await expect(buildPack(options({ encodeSound: broken }))).rejects.toThrow("cannot convert sound");
    await expect(stat(join(out, "sounds", "level_up.mp3.tmp"))).rejects.toThrow();
  });

  it("packs what items look like on the ground and the icon sheet", async () => {
    await buildPack(options());
    const loot = (await readJson(join(out, "sprites", "loot", "longsword.json"))) as { images: string[] };
    expect(loot.images).toEqual(["longsword.webp"]);
    expect((await sharp(join(out, "sprites", "loot", "longsword.webp")).metadata()).format).toBe("webp");
    const icons = await sharp(join(out, "icons", "icons.webp")).metadata();
    expect(icons.format).toBe("webp");
    expect(icons.width).toBe(8);
  });

  it("packs the skill effects the profile registers, under sprites/effects, and no others", async () => {
    await buildPack(options());
    const quake = (await readJson(join(out, "sprites", "effects", "quake.json"))) as { images: string[] };
    expect(quake.images).toEqual(["quake.webp"]);
    expect((await sharp(join(out, "sprites", "effects", "quake.webp")).metadata()).format).toBe("webp");
    await expect(stat(join(out, "sprites", "effects", "bear_trap.json"))).rejects.toThrow();
  });

  it("gives every frame of an effect all eight directions, repeating the ones it has", async () => {
    await buildPack(options());
    const quake = (await readJson(join(out, "sprites", "effects", "quake.json"))) as { actions: { power: { frames: unknown[][] } } };
    const [first] = quake.actions.power.frames;
    expect(first).toHaveLength(8);
    // Directions 3..7 repeat 0..2, so a variant picked from any of them is real art.
    expect(first?.[3]).toEqual(first?.[0]);
    expect(first?.[5]).toEqual(first?.[2]);
  });

  it("fails clearly when the icon sheet is missing or does not fit the icon size", async () => {
    await rm(join(source, "mods", "core", "images", "icons", "icons.png"));
    await expect(buildPack(options())).rejects.toThrow("engine/icons.txt: missing image images/icons/icons.png");

    await putImage(join(source, "mods", "core", "images", "icons", "icons.png"));
    await put(join(source, "mods", "core", "engine", "resolutions.txt"), "icon_size=16\n");
    await expect(buildPack(options())).rejects.toThrow("is narrower than one 16-pixel icon");
  });

  it("cuts sprite sheets into WebP sheets per group of actions, next to their frame tables", async () => {
    await buildPack(options());
    const sprite = (await readJson(join(out, "sprites", "enemies", "zombie.json"))) as {
      images: string[];
      tint: unknown;
      actions: { stance: { image: number; durationMs: number; loop: string; frames: number[][][] } };
    };
    expect(sprite.images).toEqual(["zombie_move.webp"]);
    expect(sprite.actions.stance.image).toBe(0);
    expect(sprite.tint).toBeNull();
    expect(sprite.actions.stance.durationMs).toBe(800);
    expect(sprite.actions.stance.frames[0]).toHaveLength(8);
    expect(sprite.actions.stance.frames[0]?.[0]).toEqual([0, 0, 4, 4, 2, 3]);

    // Only the frames the actions show are kept: one 4x4 piece of the 8x8 original.
    const meta = await sharp(join(out, "sprites", "enemies", "zombie_move.webp")).metadata();
    expect(meta.format).toBe("webp");
    expect([meta.width, meta.height]).toEqual([4, 4]);
  });

  it("resolves a tinted variant to the sheet it reuses", async () => {
    await buildPack(options());
    const variant = (await readJson(join(out, "sprites", "enemies", "frozen_zombie.json"))) as {
      images: string[];
      tint: number[];
      actions: Record<string, unknown>;
    };
    expect(variant.images).toEqual(["zombie_move.webp"]);
    expect(variant.tint).toEqual([223, 223, 255]);
    expect(Object.keys(variant.actions)).toEqual(["stance"]);
    await expect(stat(join(out, "sprites", "enemies", "frozen_zombie_move.webp"))).rejects.toThrow();
  });

  it("writes hero layers per gender and the tileset", async () => {
    await buildPack(options());
    await stat(join(out, "sprites", "avatar", "male", "chain_cuirass_move.webp"));
    await stat(join(out, "sprites", "avatar", "female", "chain_cuirass.json"));
    const tileset = (await readJson(join(out, "tilesets", "grassland.json"))) as {
      sheets: { image: string; tiles: Record<string, number[]> }[];
    };
    expect(tileset.sheets).toHaveLength(1);
    expect(tileset.sheets[0]?.image).toBe("tileset_grassland.webp");
    expect(tileset.sheets[0]?.tiles["16"]).toEqual([0, 0, 4, 4, 2, 2]);
    await stat(join(out, "tilesets", "tileset_grassland.webp"));
  });

  it("ships the credits with the licence and source noted on top", async () => {
    await buildPack(options());
    const credits = await readFile(join(out, "CREDITS.txt"), "utf8");
    expect(credits).toContain("CC-BY-SA 3.0");
    expect(credits).toContain("https://github.com/flareteam/flare-game");
    expect(credits).toContain("abc123");
    expect(credits).toContain("Flare Game Credits");
  });

  it("lets a later mod override a definition from an earlier one", async () => {
    const campaign = join(source, "mods", "campaign");
    await put(join(campaign, "animations", "enemies", "zombie.txt"), animation("images/enemies/zombie_dark.png"));
    await putImage(join(campaign, "images", "enemies", "zombie_dark.png"));
    // Without the earlier mod's image the build still works: the override's is the one cut.
    await rm(join(source, "mods", "core", "images", "enemies", "zombie.png"));
    await buildPack(options());
    const sprite = (await readJson(join(out, "sprites", "enemies", "zombie.json"))) as { images: string[] };
    expect(sprite.images).toEqual(["zombie_dark_move.webp"]);
    // The variant includes zombie.txt, so it follows the override too.
    const variant = (await readJson(join(out, "sprites", "enemies", "frozen_zombie.json"))) as { images: string[] };
    expect(variant.images).toEqual(["zombie_dark_move.webp"]);
  });

  it("makes the sheets once for sprites that cut one original alike, and apart for ones that do not", async () => {
    const core = join(source, "mods", "core");
    // A "runner" drawing the zombie's sheet with the same frames, and a
    // "giant" drawing it with a frame of a different size.
    await put(join(core, "animations", "enemies", "zombie_runner.txt"), animation("images/enemies/zombie.png"));
    const other = Array.from({ length: 8 }, (_, d) => `frame=0,${d},0,0,8,8,4,6`).join("\n");
    await put(join(core, "animations", "enemies", "zombie_giant.txt"), `image=images/enemies/zombie.png\n\n[stance]\nframes=1\nduration=800ms\ntype=looped\n${other}\n`);
    const { files } = await buildPack(options());
    const imagesOf = async (name: string): Promise<string[]> =>
      ((await readJson(join(out, "sprites", "enemies", `${name}.json`))) as { images: string[] }).images;
    expect(await imagesOf("zombie_runner")).toEqual(["zombie_move.webp"]);
    expect(await imagesOf("zombie")).toEqual(["zombie_move.webp"]);
    expect(await imagesOf("zombie_giant")).toEqual(["zombie_giant_move.webp"]);
    expect(files["sprites/enemies/zombie_giant_move.webp"]).toMatch(/^[0-9a-f]{12}$/);
    expect(Object.keys(files).filter((path) => path.includes("zombie_runner_"))).toEqual([]);
  });

  it("skips images that are already up to date", async () => {
    const converted: string[] = [];
    await buildPack(options({ log: (line) => converted.push(line) }));
    const first = converted.filter((line) => line.startsWith("convert")).length;
    expect(first).toBeGreaterThan(0);

    const again: string[] = [];
    await buildPack(options({ log: (line) => again.push(line) }));
    expect(again.filter((line) => line.startsWith("convert"))).toHaveLength(0);

    // Touching a source image makes it stale again.
    const future = new Date(Date.now() + 60_000);
    await utimes(join(source, "mods", "core", "images", "enemies", "zombie.png"), future, future);
    const third: string[] = [];
    await buildPack(options({ log: (line) => third.push(line) }));
    expect(third.filter((line) => line.startsWith("convert"))).toHaveLength(1);
  });

  it("packs a sprite whose actions live on separate sheets", async () => {
    const core = join(source, "mods", "core");
    const frames = (sheet: string): string => Array.from({ length: 8 }, (_, d) => `frame=0,${d},0,0,4,4,2,3,${sheet}`).join("\n");
    await put(
      join(core, "animations", "enemies", "minotaur.txt"),
      [
        "image=images/enemies/minotaur/minotaur_stance.png,stance",
        "image=images/enemies/minotaur/minotaur_die.png,die",
        `[stance]\nframes=1\nduration=800ms\ntype=looped\n${frames("stance")}`,
        `[die]\nframes=1\nduration=400ms\ntype=play_once\n${frames("die")}`,
        `[critdie]\nframes=1\nduration=400ms\ntype=play_once\n${frames("die")}`,
      ].join("\n"),
    );
    await putImage(join(core, "images", "enemies", "minotaur", "minotaur_stance.png"));
    await putImage(join(core, "images", "enemies", "minotaur", "minotaur_die.png"));

    await buildPack(options());
    const sprite = (await readJson(join(out, "sprites", "enemies", "minotaur.json"))) as {
      images: string[];
      actions: Record<string, { image: number }>;
    };
    // Standing comes from one original, dying from the other; each group gets its own sheet.
    expect(sprite.images).toEqual(["minotaur_move.webp", "minotaur_hit.webp"]);
    expect(sprite.actions.stance?.image).toBe(0);
    expect(sprite.actions.die?.image).toBe(1);
    expect(sprite.actions.critdie?.image).toBe(1);
    await stat(join(out, "sprites", "enemies", "minotaur_hit.webp"));
  });

  it("lists only files this build produced, and names the stray ones it found", async () => {
    await put(join(out, "sprites", "enemies", "retired_monster.json"), "{}");
    await put(join(out, "sounds", "half_written.mp3.tmp"), "cut off");
    const logged: string[] = [];
    const files = (await buildPack(options({ log: (line) => logged.push(line) }))).files;
    expect(files["sprites/enemies/retired_monster.json"]).toBeUndefined();
    expect(files["sounds/half_written.mp3.tmp"]).toBeUndefined();
    expect(files["CREDITS.txt"]).toMatch(/^[0-9a-f]{12}$/);
    expect(logged.some((line) => line.includes("sprites/enemies/retired_monster.json"))).toBe(true);
    expect(logged.some((line) => line.includes("sounds/half_written.mp3.tmp"))).toBe(true);
  });

  it("cuts a sheet again when its frame table moved, though the image did not change", async () => {
    await buildPack(options());
    const zombie = join(source, "mods", "core", "animations", "enemies", "zombie.txt");
    // Every frame of the zombie is now 3 pixels wide instead of 4; the
    // image is untouched and older than the sheets cut from it.
    const narrower = Array.from({ length: 8 }, (_, d) => `frame=0,${d},0,0,3,4,2,3`).join("\n");
    await put(zombie, `image=images/enemies/zombie.png\n\n[stance]\nframes=1\nduration=800ms\ntype=looped\n${narrower}\n`);
    const again: string[] = [];
    await buildPack(options({ log: (line) => again.push(line) }));
    expect(again.some((line) => line.startsWith("convert") && line.includes("zombie"))).toBe(true);
    // The others are left alone.
    expect(again.some((line) => line.startsWith("convert") && line.includes("chain_cuirass"))).toBe(false);
  });

  it("builds the same pack, byte for byte, from the same input", async () => {
    const first = (await buildPack(options())).files;
    await rm(out, { recursive: true, force: true });
    const second = (await buildPack(options())).files;
    expect(second).toEqual(first);
    expect(Object.keys(second)).toEqual(Object.keys(first).sort((a, b) => (a < b ? -1 : a > b ? 1 : 0)));
  });

  it("removes files the manifest does not list when asked to clean, and only then", async () => {
    await put(join(out, "sprites", "enemies", "retired_monster.json"), "{}");
    await put(join(out, "sprites", "enemies", "retired_monster.webp"), "old sheet");
    await buildPack(options());
    await stat(join(out, "sprites", "enemies", "retired_monster.json"));

    const logged: string[] = [];
    const manifest = await buildPack(options({ clean: true, log: (line) => logged.push(line) }));
    await expect(stat(join(out, "sprites", "enemies", "retired_monster.json"))).rejects.toThrow();
    await expect(stat(join(out, "sprites", "enemies", "retired_monster.webp"))).rejects.toThrow();
    expect(logged.some((line) => line.startsWith("removed") && line.includes("retired_monster.webp"))).toBe(true);
    // Everything the manifest lists, and the files that say what the versions are, stay.
    for (const path of Object.keys(manifest.files)) await stat(join(out, path));
    await stat(join(out, "manifest.json"));
    await stat(join(out, ".build.json"));
  });

  it("converts everything again when any encoder setting changed, not just the quality", async () => {
    await buildPack(options());
    // A stamp from a build that recorded the quality alone, as older builds did.
    await writeFile(join(out, ".build.json"), JSON.stringify({ quality: 80 }));
    const again: string[] = [];
    await buildPack(options({ log: (line) => again.push(line) }));
    expect(again.filter((line) => line.startsWith("convert")).length).toBeGreaterThanOrEqual(4);
  });

  it("converts everything again when the quality setting changes", async () => {
    await buildPack(options({ quality: 80 }));
    const again: string[] = [];
    await buildPack(options({ quality: 60, log: (line) => again.push(line) }));
    expect(again.filter((line) => line.startsWith("convert")).length).toBeGreaterThanOrEqual(4);
  });

  it("cuts a sheet too large for common graphics cards down to sheets that fit", async () => {
    const core = join(source, "mods", "core");
    await put(join(core, "animations", "enemies", "giant.txt"), animation("images/enemies/giant.png"));
    await mkdir(join(core, "images", "enemies"), { recursive: true });
    await sharp({ create: { width: 4100, height: 8, channels: 4, background: { r: 1, g: 2, b: 3, alpha: 1 } } })
      .png()
      .toFile(join(core, "images", "enemies", "giant.png"));
    const manifest = await buildPack(options());
    expect(manifest.enemies).toContain("giant");
    const meta = await sharp(join(out, "sprites", "enemies", "giant_move.webp")).metadata();
    expect(Math.max(meta.width ?? 0, meta.height ?? 0)).toBeLessThanOrEqual(4096);
  });

  it("leaves out a sprite with a single frame too large for common graphics cards", async () => {
    const core = join(source, "mods", "core");
    const frames = Array.from({ length: 8 }, (_, d) => `frame=0,${d},0,0,4100,4,0,0`).join("\n");
    await put(join(core, "animations", "enemies", "giant.txt"), `image=images/enemies/giant.png\n\n[stance]\nframes=1\nduration=800ms\ntype=looped\n${frames}\n`);
    await mkdir(join(core, "images", "enemies"), { recursive: true });
    await sharp({ create: { width: 4100, height: 8, channels: 4, background: { r: 1, g: 2, b: 3, alpha: 1 } } })
      .png()
      .toFile(join(core, "images", "enemies", "giant.png"));
    const lines: string[] = [];
    const manifest = await buildPack(options({ log: (line) => lines.push(line) }));
    expect(manifest.enemies).not.toContain("giant");
    expect(lines.some((line) => line.startsWith("skip") && line.includes("giant"))).toBe(true);
    await expect(stat(join(out, "sprites", "enemies", "giant.json"))).rejects.toThrow();
  });

  it("converts the music the game plays and says which piece it could not find", async () => {
    const lines: string[] = [];
    const manifest = await buildPack(options({ log: (line) => lines.push(line) }));
    expect(manifest.music).toEqual(["town_theme"]);
    expect(await readFile(join(out, "music", "town_theme.mp3"), "utf8")).toBe("music of town tune");
    await expect(stat(join(out, "music", "title_theme.mp3"))).rejects.toThrow();
    expect(lines.some((line) => line.startsWith("no music overworld_theme"))).toBe(true);
  });

  it("rejects a definition whose name could not be used in a URL", async () => {
    await put(join(source, "mods", "core", "animations", "enemies", "Bad-Name.txt"), animation("images/enemies/zombie.png"));
    await expect(buildPack(options())).rejects.toThrow("Bad-Name");
  });

  it("refuses paths that lead outside the mods", async () => {
    await put(join(source, "mods", "campaign", "animations", "enemies", "sneaky.txt"), "INCLUDE ../../../secret.txt\n");
    await expect(buildPack(options())).rejects.toThrow("outside");
  });

  it("does not leave a half-written image behind when conversion fails", async () => {
    await writeFile(join(source, "mods", "core", "images", "enemies", "zombie.png"), "this is not a png");
    await expect(buildPack(options())).rejects.toThrow("zombie.png");
    await expect(stat(join(out, "sprites", "enemies", "zombie_move.webp"))).rejects.toThrow();
    await expect(stat(join(out, "sprites", "enemies", "zombie_move.webp.tmp"))).rejects.toThrow();
  });

  it("fails clearly when a definition points at a missing image", async () => {
    await rm(join(source, "mods", "core", "images", "enemies", "zombie.png"));
    await expect(buildPack(options())).rejects.toThrow("images/enemies/zombie.png");
  });

  it("fails clearly when an include cannot be resolved", async () => {
    await put(join(source, "mods", "campaign", "animations", "enemies", "ghost.txt"), "INCLUDE animations/enemies/nobody.txt\n");
    await expect(buildPack(options())).rejects.toThrow("nobody.txt");
  });

  it("fails clearly when a requested tileset does not exist", async () => {
    await expect(buildPack(options({ tilesets: ["lava"] }))).rejects.toThrow("tileset_lava.txt");
  });
});
