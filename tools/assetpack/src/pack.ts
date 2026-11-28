import { createHash } from "node:crypto";
import { mkdir, readFile, readdir, rm, writeFile } from "node:fs/promises";
import { basename, dirname, join, relative, resolve, sep } from "node:path";
import { parseIconSet } from "./flare/icons.ts";
import { FLARE_PRESENTATION } from "./flare/profile.ts";
import { type Slot, parseHeroLayers, parseItemSlots } from "./flare/layers.ts";
import { type TilesetDef, parseTilesets } from "./flare/tileset.ts";
import { WEBP_SETTINGS, convertToWebp, imageSize, runPool } from "./images.ts";
import { ModStack } from "./modstack.ts";
import { ACTION_GROUPS, LAYOUT_VERSION, byCodeUnits, regroup } from "./regroup.ts";
import { type SheetJob, renderSheets } from "./sheets.ts";
import { MP3_ARGS, MUSIC_ARGS, type SoundEncoder, convertSound, ffmpegMp3, ffmpegMusic } from "./sounds.ts";
import type { FrameRect } from "./flare/animation.ts";
import { type ResolvedSprite, type SpriteFile, resolveSprite, webpName } from "./sprites.ts";

const HERO_GENDERS = ["male", "female"] as const;
/**
 * The town people the game places. Flare has many more; only these are
 * converted, so the pack carries no art nothing draws.
 */
export const NPC_NAMES: ReadonlySet<string> = new Set(["wandering_trader", "guild_man", "peasant_man1", "peasant_woman1", "knight"]);
const CONVERT_CONCURRENCY = 4;
/**
 * A sprite whose original sheets hold more pixels than this is cut on its
 * own: cutting decodes every original at once (4 bytes a pixel), and four
 * such jobs side by side would need well over a gigabyte.
 */
const BIG_SPRITE_PIXELS = 24_000_000;
const SOURCE_NAME = "Flare: Empyrean Campaign";
const SOURCE_URL = "https://github.com/flareteam/flare-game";
const LICENSE_ID = "CC-BY-SA-3.0";
/** Size of one map tile in the source art, in pixels. */
const TILE_SIZE = { width: 192, height: 96 } as const;
/** Largest sheet side that every WebGL device is expected to handle. */
const MAX_SHEET_SIDE = 4096;
/** Names become part of URLs; the client accepts exactly this pattern. */
const ASSET_NAME = /^[a-z0-9_]+$/;
/** Records the settings of the last build so a change forces a rebuild. */
const BUILD_STAMP = ".build.json";
const ICONS_FILE = "engine/icons.txt";
const RESOLUTIONS_FILE = "engine/resolutions.txt";
/** The icon sheet's name in the pack. */
const ICON_SHEET = "icons.webp";
/**
 * Folders of sound effects to pack, under soundfx/ ("" is soundfx/ itself).
 * Music, ambience and voices are left out: they are large and the game
 * does not use them yet.
 */
const SOUND_DIRS = ["", "enemies", "inventory", "powers", "steps"] as const;
/**
 * Background music: a calm piece for town and one for the wilds. Each is
 * a few minutes long and loops; together they stay near 3 MB, and the
 * client fetches one only once the game has started.
 */
export const MUSIC_TRACKS = ["town_theme", "overworld_theme"] as const;
const MUSIC_DIR = "music";
const SOUND_SOURCE = ".ogg";
/** Files the client fetches without a version: they say what the versions are. */
const UNVERSIONED = new Set(["manifest.json", BUILD_STAMP]);
/** Hex digits of a file's content hash kept in the manifest. */
const HASH_LENGTH = 12;
const HASH_CONCURRENCY = 8;
const CREDITS_FILE = "CREDITS.txt";
const SOUND_TARGET = ".mp3";

export interface PackOptions {
  /** Checkout of the flare-game repository. */
  readonly sourceRoot: string;
  /** Mods to layer, earliest first. */
  readonly mods: readonly string[];
  readonly outDir: string;
  /** Source revision, recorded for attribution. */
  readonly commit: string;
  /** Tileset names, e.g. "grassland" for tilesetdefs/tileset_grassland.txt. */
  readonly tilesets: readonly string[];
  /** WebP quality, 1-100. */
  readonly quality: number;
  /** Encodes sounds; ffmpeg unless a test supplies its own. */
  readonly encodeSound?: SoundEncoder;
  /** Encodes music; ffmpeg unless a test supplies its own. */
  readonly encodeMusic?: SoundEncoder;
  readonly log: (line: string) => void;
  /**
   * Deletes the files under the pack the new manifest does not list (old
   * sheets, cut-off conversions). Off by default; the command line allows
   * it only for a pack folder under web/public/packs.
   */
  readonly clean?: boolean;
}

/**
 * Whether a folder is one the tool may clean: a pack folder right under
 * web/public/packs, never that folder itself or anywhere else.
 */
export function cleanableOutDir(outDir: string): boolean {
  const dir = resolve(outDir);
  const packs = dirname(dir);
  const pub = dirname(packs);
  const web = dirname(pub);
  return (
    ASSET_NAME.test(basename(dir)) && basename(packs) === "packs" && basename(pub) === "public" && basename(web) === "web"
  );
}

/** The index the client loads first. */
export type PackManifest = typeof FLARE_PRESENTATION & {
  readonly pack: "flare";
  readonly version: 2;
  readonly license: string;
  readonly source: { readonly name: string; readonly url: string; readonly commit: string };
  readonly tile: { readonly width: number; readonly height: number };
  /** Draw order of body slots for each sprite direction, back to front. */
  readonly layerOrder: readonly (readonly Slot[])[];
  /** Equipment graphic -> the body slot it covers. */
  readonly slots: Readonly<Record<string, Slot>>;
  readonly heroes: Readonly<Record<string, readonly string[]>>;
  readonly enemies: readonly string[];
  /** Town people: merchants and the like. */
  readonly npcs: readonly string[];
  readonly tilesets: readonly string[];
  /** Sprites of items lying on the ground. */
  readonly loot: readonly string[];
  /** The sheet of square item icons; icon n is at column n % columns, row floor(n / columns). */
  readonly icons: { readonly image: string; readonly size: number; readonly columns: number };
  /** Sound effects, as keys like "melee_attack" or "enemies/goblin_hit"; each is sounds/<key>.mp3. */
  readonly sounds: readonly string[];
  /** Music tracks, as keys like "town_theme"; each is music/<key>.mp3. */
  readonly music: readonly string[];
  /**
   * A short content hash of every file in the pack, by path. The client
   * asks for path?v=hash, so a file can be cached for good: when it
   * changes, so does its address.
   */
  readonly files: Readonly<Record<string, string>>;
};

/** An image converted as it is, or a sprite's sheets cut anew from its originals. */
type ImageJob =
  | { readonly kind: "convert"; readonly source: string; readonly target: string }
  | { readonly kind: "sheets"; readonly sources: readonly string[]; readonly sheets: readonly SheetJob[] };

function targetsOf(job: ImageJob): string[] {
  return job.kind === "convert" ? [job.target] : job.sheets.map((sheet) => sheet.target);
}

/** What makes two jobs for one key the same work. */
function signature(job: ImageJob): string {
  return job.kind === "convert" ? job.source : JSON.stringify([job.sources, job.sheets]);
}

async function writeJson(path: string, value: unknown): Promise<void> {
  await mkdir(dirname(path), { recursive: true });
  await writeFile(path, JSON.stringify(value));
}

function assertAssetName(name: string, what: string): void {
  if (!ASSET_NAME.test(name)) {
    throw new Error(`${what} "${name}" must use only lower-case letters, digits and underscores`);
  }
}

/** Queues image work; two different pieces of work may never write the same file. */
function queue(jobs: Map<string, ImageJob>, key: string, job: ImageJob): void {
  const existing = jobs.get(key);
  if (existing && signature(existing) !== signature(job)) {
    throw new Error(`two different images would both be written to ${key}`);
  }
  jobs.set(key, job);
}

/** Absolute source path of each sheet, or null when the sprite must be left out. */
async function usableSheets(stack: ModStack, definition: string, images: readonly string[], log: PackOptions["log"]): Promise<string[] | null> {
  const sources: string[] = [];
  for (const image of images) {
    const source = await stack.resolve(image);
    if (!source) {
      throw new Error(`${definition}: missing image ${image}`);
    }
    const size = await imageSize(source);
    if (Math.max(size.width, size.height) > MAX_SHEET_SIDE) {
      log(`skip ${definition}: sheet ${image} is ${size.width}x${size.height}, larger than ${MAX_SHEET_SIDE}`);
      return null;
    }
    sources.push(source);
  }
  return sources;
}

/**
 * Writes the frame tables of every definition in a folder and queues its
 * images; with a list of names, only of those.
 */
async function packSpriteGroup(
  stack: ModStack,
  group: string,
  options: PackOptions,
  jobs: Map<string, ImageJob>,
  { only, split, as }: { readonly only?: ReadonlySet<string>; readonly split: boolean; readonly as?: string },
): Promise<string[]> {
  const packed: string[] = [];
  // Flare's folder name need not be the pack's: its powers become the pack's effects.
  const folder = join(options.outDir, "sprites", as ?? group);
  for (const name of await stack.definitionNames(`animations/${group}`)) {
    if (only && !only.has(name)) continue;
    const definition = `animations/${group}/${name}.txt`;
    assertAssetName(name, `definition ${definition}: name`);
    const sprite = await resolveSprite(stack, definition);
    if (split) {
      const sources = await sourceSheets(stack, definition, sprite.sourceImages);
      let cut: { readonly file: SpriteFile; readonly job: ImageJob; readonly key: string };
      try {
        cut = cutSheets(sprite, sources, folder, jobs);
      } catch (error: unknown) {
        options.log(`skip ${definition}: ${error instanceof Error ? error.message : String(error)}`);
        continue;
      }
      queue(jobs, cut.key, cut.job);
      await writeJson(join(folder, `${name}.json`), cut.file);
    } else {
      const sources = await usableSheets(stack, definition, sprite.sourceImages, options.log);
      if (!sources) continue;
      sources.forEach((source, index) => {
        const target = join(folder, sprite.file.images[index] ?? "");
        queue(jobs, target, { kind: "convert", source, target });
      });
      await writeJson(join(folder, `${name}.json`), allDirections(sprite.file));
    }
    packed.push(name);
  }
  return packed;
}

/** Directions every frame of a pack's sprite has (docs/art_spec.md §3). */
const DIRECTIONS = 8;

/**
 * A sprite whose frames have fewer than eight directions (Flare's effects
 * keep a few variants there) gets them all, repeating the ones it has: any
 * direction the game picks is then real art.
 */
function allDirections(file: SpriteFile): SpriteFile {
  const actions = Object.fromEntries(
    Object.entries(file.actions).map(([name, action]) => [
      name,
      {
        ...action,
        frames: action.frames.map((frame) =>
          frame.length === 0 || frame.length >= DIRECTIONS ? frame : Array.from({ length: DIRECTIONS }, (_, d) => frame[d % frame.length] as FrameRect),
        ),
      },
    ]),
  );
  return { ...file, actions };
}

/**
 * Plans a sprite's new sheets. Several Flare sprites draw from one sheet
 * (tinted variants, or a "runner" that shares a goblin's frames); the new
 * sheets are named after that sheet so they are made and downloaded once.
 * Only when two sprites cut the same sheet differently does each get
 * sheets of its own name.
 */
function cutSheets(
  sprite: ResolvedSprite,
  sources: readonly string[],
  folder: string,
  jobs: ReadonlyMap<string, ImageJob>,
): { file: SpriteFile; job: ImageJob; key: string } {
  const shared = sprite.sourceImages.length === 1 ? webpName(sprite.sourceImages[0] ?? "").replace(/\.webp$/, "") : null;
  for (const base of shared && shared !== sprite.owner ? [shared, sprite.owner] : [sprite.owner]) {
    assertAssetName(base, `sheet of ${sprite.owner}`);
    const { file, sheets } = regroup(sprite.file, base, MAX_SHEET_SIDE);
    const job: ImageJob = { kind: "sheets", sources, sheets: sheets.map((plan) => ({ plan, target: join(folder, plan.name) })) };
    const key = join(folder, base);
    const existing = jobs.get(key);
    if (!existing || signature(existing) === signature(job)) return { file, job, key };
  }
  throw new Error(`${sprite.owner}: its sheets would clash with another sprite's`);
}

/** Absolute source path of each sheet; any size, since the sheets are cut anew. */
async function sourceSheets(stack: ModStack, definition: string, images: readonly string[]): Promise<string[]> {
  const sources: string[] = [];
  for (const image of images) {
    const source = await stack.resolve(image);
    if (!source) throw new Error(`${definition}: missing image ${image}`);
    sources.push(source);
  }
  return sources;
}

async function packTileset(stack: ModStack, name: string, outDir: string, jobs: Map<string, ImageJob>): Promise<void> {
  const definition = `tilesetdefs/tileset_${name}.txt`;
  const sections: TilesetDef[] = parseTilesets(await stack.read(definition), definition);
  const sheets = [];
  for (const section of sections) {
    const source = await stack.resolve(section.image);
    if (!source) {
      throw new Error(`${definition}: missing image ${section.image}`);
    }
    const image = webpName(section.image);
    const target = join(outDir, "tilesets", image);
    queue(jobs, target, { kind: "convert", source, target });
    sheets.push({ image, tiles: section.tiles, animations: section.animations });
  }
  await writeJson(join(outDir, "tilesets", `${name}.json`), { sheets });
}

/** Queues the item icon sheet and describes its grid. */
async function packIcons(stack: ModStack, outDir: string, jobs: Map<string, ImageJob>): Promise<PackManifest["icons"]> {
  const set = parseIconSet(await stack.read(ICONS_FILE), ICONS_FILE, await stack.read(RESOLUTIONS_FILE), RESOLUTIONS_FILE);
  const source = await stack.resolve(set.image);
  if (!source) {
    throw new Error(`${ICONS_FILE}: missing image ${set.image}`);
  }
  const { width } = await imageSize(source);
  const columns = Math.floor(width / set.size);
  if (columns < 1) {
    throw new Error(`${ICONS_FILE}: ${set.image} is narrower than one ${set.size}-pixel icon`);
  }
  const target = join(outDir, "icons", ICON_SHEET);
  queue(jobs, target, { kind: "convert", source, target });
  return { image: ICON_SHEET, size: set.size, columns };
}

/** Converts the sound effects and returns their keys. */
async function packSounds(stack: ModStack, options: PackOptions, force: boolean): Promise<string[]> {
  const keys: string[] = [];
  const jobs: { source: string; target: string }[] = [];
  for (const dir of SOUND_DIRS) {
    for (const name of await stack.fileNames(join("soundfx", dir), SOUND_SOURCE)) {
      assertAssetName(name, `sound soundfx/${dir}/${name}`);
      const key = dir === "" ? name : `${dir}/${name}`;
      const source = await stack.resolve(join("soundfx", dir, `${name}${SOUND_SOURCE}`));
      if (!source) continue;
      keys.push(key);
      jobs.push({ source, target: join(options.outDir, "sounds", `${key}${SOUND_TARGET}`) });
    }
  }
  const encode = options.encodeSound ?? ffmpegMp3;
  await runPool(jobs, CONVERT_CONCURRENCY, async (job) => {
    if (await convertSound(job.source, job.target, encode, force)) options.log(`convert ${job.target}`);
  });
  return keys;
}

/** Converts the music tracks the game plays and returns their keys. */
async function packMusic(stack: ModStack, options: PackOptions, force: boolean): Promise<string[]> {
  const keys: string[] = [];
  const encode = options.encodeMusic ?? ffmpegMusic;
  for (const key of MUSIC_TRACKS) {
    const source = await stack.resolve(join(MUSIC_DIR, `${key}${SOUND_SOURCE}`));
    if (!source) {
      options.log(`no music ${key}: ${MUSIC_DIR}/${key}${SOUND_SOURCE} is not in the source`);
      continue;
    }
    const target = join(options.outDir, MUSIC_DIR, `${key}${SOUND_TARGET}`);
    if (await convertSound(source, target, encode, force)) options.log(`convert ${target}`);
    keys.push(key);
  }
  return keys;
}

/** What one build wrote, as paths inside the pack with forward slashes. */
interface Produced {
  readonly heroes: Readonly<Record<string, readonly string[]>>;
  readonly enemies: readonly string[];
  readonly npcs: readonly string[];
  readonly loot: readonly string[];
  readonly effects: readonly string[];
  readonly tilesets: readonly string[];
  readonly sounds: readonly string[];
  readonly music: readonly string[];
  readonly images: Iterable<string>;
}

function producedPaths(outDir: string, produced: Produced): string[] {
  const sprites = (folder: string, names: readonly string[]): string[] => names.map((name) => `sprites/${folder}/${name}.json`);
  return [
    ...Object.entries(produced.heroes).flatMap(([gender, names]) => sprites(`avatar/${gender}`, names)),
    ...sprites("enemies", produced.enemies),
    ...sprites("npcs", produced.npcs),
    ...sprites("loot", produced.loot),
    ...sprites("effects", produced.effects),
    ...produced.tilesets.map((name) => `tilesets/${name}.json`),
    ...produced.sounds.map((key) => `sounds/${key}${SOUND_TARGET}`),
    ...produced.music.map((key) => `${MUSIC_DIR}/${key}${SOUND_TARGET}`),
    ...[...produced.images].map((target) => packPath(outDir, target)),
    CREDITS_FILE,
  ];
}

function packPath(outDir: string, absolute: string): string {
  return relative(outDir, absolute).split(sep).join("/");
}

/**
 * Hashes the files this build produced. Anything else under the pack (left
 * from an earlier build, or cut off by an interrupted one) is not listed.
 * It is named in the log, or removed when `clean` asks for it.
 */
async function hashFiles(outDir: string, paths: readonly string[], log: PackOptions["log"], clean: boolean): Promise<Record<string, string>> {
  const wanted = new Set(paths);
  for (const entry of await readdir(outDir, { withFileTypes: true, recursive: true })) {
    const path = packPath(outDir, join(entry.parentPath, entry.name));
    if (!entry.isFile() || wanted.has(path) || UNVERSIONED.has(path)) continue;
    if (clean) {
      await rm(join(outDir, path), { force: true });
      log(`removed stray file: ${path}`);
    } else {
      log(`stray file, not in the manifest: ${path}`);
    }
  }
  const hashes = new Map<string, string>();
  await runPool([...wanted], HASH_CONCURRENCY, async (path) => {
    hashes.set(path, createHash("sha256").update(await readFile(join(outDir, path))).digest("hex").slice(0, HASH_LENGTH));
  });
  return Object.fromEntries([...hashes].sort(([a], [b]) => byCodeUnits(a, b)));
}

async function writeCredits(options: PackOptions): Promise<void> {
  const original = await readFile(join(options.sourceRoot, "CREDITS.txt"), "utf8");
  const header = [
    `Art, sound and data in this pack come from ${SOURCE_NAME}.`,
    `Source: ${SOURCE_URL} (revision ${options.commit})`,
    "License: CC-BY-SA 3.0 (https://creativecommons.org/licenses/by-sa/3.0/)",
    "Changes: sprite sheets were cut into one sheet per group of actions and converted to WebP; frame tables were converted to JSON; sound effects and music were converted to MP3.",
    "",
    "The original credits follow.",
    "",
    "",
  ].join("\n");
  await mkdir(options.outDir, { recursive: true });
  await writeFile(join(options.outDir, CREDITS_FILE), header + original);
}

/** Every setting that changes what a conversion writes. */
function buildSettings(options: PackOptions): string {
  return JSON.stringify({
    quality: options.quality,
    webp: WEBP_SETTINGS,
    mp3: MP3_ARGS,
    music: MUSIC_ARGS,
    sheets: { groups: ACTION_GROUPS, maxSide: MAX_SHEET_SIDE, layout: LAYOUT_VERSION },
  });
}

/**
 * What the last build recorded: its settings, and the plan each cut sheet
 * was made to (by path in the pack), so a sheet whose frame table moved is
 * cut again even though its source image did not change.
 */
interface BuildStamp {
  readonly settings: unknown;
  readonly plans: Readonly<Record<string, string>>;
}

async function readStamp(outDir: string): Promise<BuildStamp | null> {
  try {
    const raw: unknown = JSON.parse(await readFile(join(outDir, BUILD_STAMP), "utf8"));
    if (typeof raw !== "object" || raw === null || !("settings" in raw)) return null;
    const plans = "plans" in raw && typeof raw.plans === "object" && raw.plans !== null ? (raw.plans as Record<string, string>) : {};
    return { settings: raw.settings, plans };
  } catch {
    return null;
  }
}

/** The recorded plans by absolute target path, the way renderSheets looks them up. */
function plansByTarget(outDir: string, stamp: BuildStamp | null): Map<string, string> {
  return new Map(Object.entries(stamp?.plans ?? {}).map(([path, hash]) => [join(outDir, ...path.split("/")), hash]));
}

/** Sprites whose cutting needs much memory are cut one at a time, after the rest. */
async function isBig(job: ImageJob): Promise<boolean> {
  if (job.kind !== "sheets") return false;
  const sizes = await Promise.all(job.sources.map(imageSize));
  return sizes.reduce((sum, size) => sum + size.width * size.height, 0) > BIG_SPRITE_PIXELS;
}

function checkedSlots(slots: Record<string, Slot>): Record<string, Slot> {
  for (const name of Object.keys(slots)) {
    assertAssetName(name, "item graphic");
  }
  return slots;
}

/** Converts the selected parts of a flare-game checkout into a client asset pack. */
export async function buildPack(options: PackOptions): Promise<PackManifest> {
  const stack = new ModStack(options.sourceRoot, options.mods);
  const jobs = new Map<string, ImageJob>();

  const heroes: Record<string, string[]> = {};
  for (const gender of HERO_GENDERS) {
    heroes[gender] = await packSpriteGroup(stack, `avatar/${gender}`, options, jobs, { split: true });
  }
  const enemies = await packSpriteGroup(stack, "enemies", options, jobs, { split: true });
  const npcs = await packSpriteGroup(stack, "npcs", options, jobs, { only: NPC_NAMES, split: true });
  // Ground items are small single sheets; they are converted as they are.
  const loot = await packSpriteGroup(stack, "loot", options, jobs, { split: false });
  // Skill effects: the power animations the profile registers, converted as they are.
  const effectSprites = new Set(Object.values(FLARE_PRESENTATION.effects).map((effect) => effect.sprite));
  const effects = await packSpriteGroup(stack, "powers", options, jobs, { only: effectSprites, split: false, as: "effects" });
  const icons = await packIcons(stack, options.outDir, jobs);
  for (const tileset of options.tilesets) {
    assertAssetName(tileset, "tileset");
    await packTileset(stack, tileset, options.outDir, jobs);
  }

  const stamp = await readStamp(options.outDir);
  const force = stamp === null || JSON.stringify(stamp.settings) !== buildSettings(options);
  const plans = plansByTarget(options.outDir, stamp);
  const convert = async (job: ImageJob): Promise<void> => {
    const wrote =
      job.kind === "convert"
        ? await convertToWebp(job.source, job.target, options.quality, force)
        : await renderSheets(job.sources, job.sheets, options.quality, force, plans);
    if (wrote) for (const target of targetsOf(job)) options.log(`convert ${target}`);
  };
  const all = [...jobs.values()];
  const big = new Set<ImageJob>();
  for (const job of all) if (await isBig(job)) big.add(job);
  await runPool(all.filter((job) => !big.has(job)), CONVERT_CONCURRENCY, convert);
  await runPool([...big], 1, convert);
  const sounds = await packSounds(stack, options, force);
  const music = await packMusic(stack, options, force);
  const images = all.flatMap(targetsOf);
  const kept = new Set(images);
  const recorded = Object.fromEntries(
    [...plans]
      .filter(([target]) => kept.has(target))
      .map(([target, hash]) => [packPath(options.outDir, target), hash] as const)
      .sort(([a], [b]) => byCodeUnits(a, b)),
  );
  await writeJson(join(options.outDir, BUILD_STAMP), { settings: JSON.parse(buildSettings(options)), plans: recorded });

  await writeCredits(options);
  const produced = { heroes, enemies, npcs, loot, effects, tilesets: options.tilesets, sounds, music, images };
  const files = await hashFiles(options.outDir, producedPaths(options.outDir, produced), options.log, options.clean ?? false);
  const manifest: PackManifest = {
    // How the art is meant to be shown: the game reads it from here (docs/art_spec.md).
    ...FLARE_PRESENTATION,
    // Only the effects whose animation the source really has.
    effects: Object.fromEntries(Object.entries(FLARE_PRESENTATION.effects).filter(([, effect]) => effects.includes(effect.sprite))),
    pack: "flare",
    version: 2,
    license: LICENSE_ID,
    source: { name: SOURCE_NAME, url: SOURCE_URL, commit: options.commit },
    tile: TILE_SIZE,
    layerOrder: parseHeroLayers(await stack.read("engine/hero_layers.txt"), "engine/hero_layers.txt"),
    slots: checkedSlots(parseItemSlots(await stack.readAll("items"))),
    heroes,
    enemies,
    npcs,
    tilesets: [...options.tilesets],
    loot,
    icons,
    sounds,
    music,
    files,
  };
  await writeJson(join(options.outDir, "manifest.json"), manifest);
  options.log(`pack written to ${options.outDir}: ${enemies.length} enemies, ${images.length} images`);
  return manifest;
}
