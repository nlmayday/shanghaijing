import { existsSync, mkdirSync, readFileSync, readdirSync, writeFileSync } from "node:fs";
import { join, resolve } from "node:path";
import { describe, expect, it } from "vitest";
import { displayScaled, validateFrameTable } from "./atlas.ts";
import { type Manifest, type ManifestEntry, buildAssets } from "./manifest.ts";
import { ATLAS_ID, FIXTURE_CELL, FIXTURE_COLUMNS, atlasPng, fixtureAtlasPng, fixtureTable, tempRoot, writeAtlas } from "./testdata.ts";
import { type PipelineConfig, loadPipeline, webpInfo } from "./webp.ts";

// P2-D16：序列帧图集与帧表进资源包（docs/architecture/assets.md §3、§4）。

const repoRoot = resolve(import.meta.dirname, "..", "..", "..");
const REPO_PIPE = loadPipeline(join(repoRoot, "data", "assets", "pipeline.yaml"));
/** 原有用例按原尺寸打包（夹具 scale 0.73 不是整数倍），缩到显示尺寸的规则单独测。 */
const PIPE: PipelineConfig = { ...REPO_PIPE, atlasDisplayScalePrefixes: [] };
const SIZE = { width: FIXTURE_COLUMNS * FIXTURE_CELL.width, height: 8 * FIXTURE_CELL.height };
const HASHED = (stem: string, ext: string): RegExp => new RegExp(`^${stem}\\.[0-9a-f]{8}\\.${ext}$`);

describe("validateFrameTable", () => {
  it("accepts the fixture frame table", () => {
    expect(validateFrameTable(fixtureTable(), ATLAS_ID, SIZE)).toEqual([]);
  });

  const cases: Array<[string, (t: Record<string, unknown>) => Record<string, unknown>, { width: number; height: number }, RegExp]> = [
    ["cell missing", (t) => ({ ...t, cell: undefined }), SIZE, /cell/],
    ["cell not positive", (t) => ({ ...t, cell: [0, 6] }), SIZE, /cell/],
    ["anchor outside the cell", (t) => ({ ...t, anchor: [8, 5] }), SIZE, /anchor/],
    ["anchor negative", (t) => ({ ...t, anchor: [4, -1] }), SIZE, /anchor/],
    ["seven directions", (t) => ({ ...t, directions: ["S", "SW", "W", "NW", "N", "NE", "E"] }), SIZE, /directions/],
    ["directions out of order", (t) => ({ ...t, directions: ["S", "SE", "E", "NE", "N", "NW", "W", "SW"] }), SIZE, /directions/],
    ["action past the last column", (t) => ({ ...t, actions: { idle: { first: 4, frames: 3, ms: 100, loop: true } } }), SIZE, /idle.*列/],
    ["action without frames", (t) => ({ ...t, actions: { idle: { first: 0, frames: 0, ms: 100, loop: true } } }), SIZE, /idle/],
    ["action without ms", (t) => ({ ...t, actions: { idle: { first: 0, frames: 1, loop: true } } }), SIZE, /idle.*ms/],
    ["hit_frame outside the action", (t) => ({ ...t, actions: { attack: { first: 0, frames: 2, ms: 100, loop: false, hit_frame: 2 } } }), SIZE, /hit_frame/],
    ["no actions", (t) => ({ ...t, actions: {} }), SIZE, /actions/],
    ["no idle action (the client needs it)", (t) => ({ ...t, actions: { walk: { first: 0, frames: 2, ms: 100, loop: true } } }), SIZE, /idle/],
    ["width not a multiple of the cell", (t) => t, { width: SIZE.width + 3, height: SIZE.height }, /宽/],
    ["height not a multiple of the cell", (t) => t, { width: SIZE.width, height: SIZE.height + 2 }, /高/],
    ["seven rows", (t) => t, { width: SIZE.width, height: 7 * FIXTURE_CELL.height }, /8 行/],
    ["wider than the 8192 texture limit", (t) => ({ ...t, cell: [8200, FIXTURE_CELL.height] }), { width: 8200, height: SIZE.height }, /8192/],
    ["taller than the 8192 texture limit", (t) => ({ ...t, cell: [FIXTURE_CELL.width, 1025] }), { width: SIZE.width, height: 8 * 1025 }, /8192/],
    ["id of another resource", (t) => ({ ...t, id: "MON_M102_DEFAULT_SPRITE_V001" }), SIZE, /id/],
  ];
  it("accepts an atlas exactly 8192 tall (the texture limit itself)", () => {
    const t = { ...fixtureTable(), cell: [FIXTURE_CELL.width, 1024] };
    expect(validateFrameTable(t, ATLAS_ID, { width: SIZE.width, height: 8 * 1024 })).toEqual([]);
  });

  it.each(cases)("rejects %s, naming the ID", (_name, edit, size, reason) => {
    const errors = validateFrameTable(edit(fixtureTable()), ATLAS_ID, size);
    expect(errors.length).toBeGreaterThan(0);
    expect(errors.join("\n")).toContain(ATLAS_ID);
    expect(errors.join("\n")).toMatch(reason);
  });
});

async function build(setup: (art: string) => void, aliases = false, pipeline = PIPE): Promise<{ manifest: Manifest; errors: string[]; warnings: string[]; out: string; art: string }> {
  const { art, licensesFile, out } = tempRoot("shj-atlas-");
  setup(art);
  let flareDir: string | null = null;
  if (aliases) {
    flareDir = join(out, "flare");
    mkdirSync(join(flareDir, "sprites", "enemies"), { recursive: true });
    writeFileSync(join(flareDir, "manifest.json"), JSON.stringify({ tile: { width: 192, height: 96 } }));
    writeFileSync(join(flareDir, "sprites", "enemies", "goblin_runner.json"), JSON.stringify({ actions: { stance: { frames: [[[0, 0, 64, 96, 32, 90]]] } } }));
  }
  const result = await buildAssets({
    ids: [ATLAS_ID],
    outDir: out,
    artDir: art,
    licensesFile,
    flareDir,
    aliases: aliases ? [{ id: ATLAS_ID, path: "sprites/enemies/goblin_runner.json", license: ATLAS_ID }] : [],
    pipeline,
  });
  return { ...result, out, art };
}

const entryOf = (m: Manifest): ManifestEntry | undefined => m.entries.find((e) => e.id === ATLAS_ID);

describe("buildAssets: art/sprites 图集与帧表", () => {
  it("packs <ID>.png + <ID>.json as an atlas entry with a frames table, manifest version 1", async () => {
    const { manifest, errors, out } = await build((art) => writeAtlas(join(art, "sprites"), ATLAS_ID, fixtureAtlasPng(), fixtureTable()));
    expect(errors).toEqual([]);
    expect(manifest.version).toBe(1);
    const e = entryOf(manifest);
    expect(e).toMatchObject({ type: "atlas", width: SIZE.width, height: SIZE.height, placeholder: false, license: ATLAS_ID });
    expect(e?.file).toMatch(HASHED(`sprites/${ATLAS_ID}`, "webp"));
    expect(e?.frames).toMatch(HASHED(`sprites/${ATLAS_ID}`, "json"));
    const written = JSON.parse(readFileSync(join(out, "manifest.json"), "utf8")) as Manifest;
    expect(written.version).toBe(1);
    expect(entryOf(written)).toEqual(e);
  });

  it("rewrites the packed frame table's image to the hashed WebP next to it and keeps the rest", async () => {
    const { manifest, out } = await build((art) => writeAtlas(join(art, "sprites"), ATLAS_ID, fixtureAtlasPng(), fixtureTable()));
    const e = entryOf(manifest)!;
    const packed = JSON.parse(readFileSync(join(out, e.frames!), "utf8")) as Record<string, unknown>;
    expect(packed.image).toBe(e.file.slice("sprites/".length));
    const { image: _a, ...rest } = packed;
    const { image: _b, ...source } = fixtureTable();
    expect(rest).toEqual(source);
  });

  it("encodes the atlas as lossless WebP with alpha, at full size", async () => {
    const { manifest, out } = await build((art) => writeAtlas(join(art, "sprites"), ATLAS_ID, fixtureAtlasPng(), fixtureTable()));
    const data = readFileSync(join(out, entryOf(manifest)!.file));
    expect(data.toString("latin1", 12, 16)).toBe("VP8L");
    expect(webpInfo(data)).toEqual({ ...SIZE, hasAlpha: true });
  });

  it("prefers the final atlas over the Flare alias", async () => {
    const { manifest } = await build((art) => writeAtlas(join(art, "sprites"), ATLAS_ID, fixtureAtlasPng(), fixtureTable()), true);
    expect(entryOf(manifest)?.type).toBe("atlas");
  });

  it("does not treat a sprite sheet without a frame table as final art: warns and keeps the Flare alias", async () => {
    const { manifest, errors, warnings } = await build((art) => writeAtlas(join(art, "sprites"), ATLAS_ID, fixtureAtlasPng(), null), true);
    expect(errors).toEqual([]);
    expect(warnings.join("\n")).toContain(ATLAS_ID);
    expect(warnings.join("\n")).toContain("帧表");
    expect(entryOf(manifest)).toMatchObject({ type: "sprite", file: "flare/sprites/enemies/goblin_runner.json", placeholder: true });
  });

  it("does not take a SPRITE png from another category as final art either", async () => {
    const { manifest, warnings } = await build((art) => writeAtlas(join(art, "monster"), ATLAS_ID, fixtureAtlasPng(), null));
    expect(warnings.join("\n")).toContain(ATLAS_ID);
    expect(entryOf(manifest)).toMatchObject({ placeholder: true, license: "SHJ_PLACEHOLDER" });
    expect(entryOf(manifest)?.frames).toBeUndefined();
  });

  it("leaves ground atlases (asset type ATLAS, no frame table) alone: type atlas without frames, no frame-table check", async () => {
    const ground = "ENV_QINGQIU_OUTER_ATLAS_V001";
    const { art, licensesFile, out } = tempRoot("shj-ground-");
    writeAtlas(join(art, "map_ground"), ground, atlasPng(5, 2, { width: 16, height: 16 }), null);
    const r = await buildAssets({ ids: [ground], outDir: out, artDir: art, licensesFile, flareDir: null, pipeline: PIPE });
    expect(r.errors).toEqual([]);
    expect(r.warnings).toEqual([]);
    const e = r.manifest.entries.find((x) => x.id === ground);
    expect(e).toMatchObject({ type: "atlas", placeholder: false });
    expect(e?.frames).toBeUndefined();
  });

  it("fails the build on a bad frame table, naming the ID and the reason", async () => {
    const bad = { ...fixtureTable(), anchor: [99, 5] };
    const { errors, manifest } = await build((art) => writeAtlas(join(art, "sprites"), ATLAS_ID, fixtureAtlasPng(), bad));
    expect(errors.join("\n")).toContain(ATLAS_ID);
    expect(errors.join("\n")).toContain("anchor");
    expect(entryOf(manifest)?.type).not.toBe("atlas");
  });

  it("fails the build when the image is not a whole grid of 8 rows", async () => {
    const { errors } = await build((art) => writeAtlas(join(art, "sprites"), ATLAS_ID, atlasPng(FIXTURE_COLUMNS, 7), fixtureTable()));
    expect(errors.join("\n")).toMatch(new RegExp(`${ATLAS_ID}.*8 行`));
  });

  it("fails the build on a frame table that is not JSON", async () => {
    const { errors } = await build((art) => {
      writeAtlas(join(art, "sprites"), ATLAS_ID, fixtureAtlasPng(), null);
      writeFileSync(join(art, "sprites", `${ATLAS_ID}.json`), "{ not json");
    });
    expect(errors.join("\n")).toContain(ATLAS_ID);
  });
});

describe("内容哈希文件名", () => {
  it("names every packed image <ID>.<hash8>.<ext>; manifest.json and licenses.json keep their names", async () => {
    const { manifest, out } = await build((art) => writeAtlas(join(art, "sprites"), ATLAS_ID, fixtureAtlasPng(), fixtureTable()));
    for (const e of manifest.entries) expect(e.file, e.id).toMatch(/\/[A-Z0-9_]+\.[0-9a-f]{8}\.(webp|png)$/);
    expect(existsSync(join(out, "manifest.json"))).toBe(true);
    expect(existsSync(join(out, "licenses.json"))).toBe(true);
  });

  it("keeps the names when the content does not change, changes them when it does, and removes the stale files", async () => {
    const { art, licensesFile, out } = tempRoot("shj-hash-");
    const run = async (): Promise<ManifestEntry> => {
      const r = await buildAssets({ ids: [ATLAS_ID], outDir: out, artDir: art, licensesFile, flareDir: null, pipeline: PIPE });
      expect(r.errors).toEqual([]);
      return entryOf(r.manifest)!;
    };
    writeAtlas(join(art, "sprites"), ATLAS_ID, fixtureAtlasPng(0), fixtureTable());
    const first = await run();
    const again = await run();
    expect(again.file).toBe(first.file);
    expect(again.frames).toBe(first.frames);
    writeAtlas(join(art, "sprites"), ATLAS_ID, fixtureAtlasPng(77), fixtureTable());
    const changed = await run();
    expect(changed.file).not.toBe(first.file);
    expect(changed.frames).not.toBe(first.frames);
    expect(readdirSync(join(out, "sprites")).sort()).toEqual([changed.file, changed.frames!].map((f) => f.slice("sprites/".length)).sort());
  });

  it("changes the frame table's name when only the frame table changes", async () => {
    const { art, licensesFile, out } = tempRoot("shj-hash-");
    const run = async (): Promise<ManifestEntry> =>
      entryOf((await buildAssets({ ids: [ATLAS_ID], outDir: out, artDir: art, licensesFile, flareDir: null, pipeline: PIPE })).manifest)!;
    writeAtlas(join(art, "sprites"), ATLAS_ID, fixtureAtlasPng(), fixtureTable());
    const first = await run();
    writeAtlas(join(art, "sprites"), ATLAS_ID, fixtureAtlasPng(), { ...fixtureTable(), scale: 0.5 });
    const second = await run();
    expect(second.file).toBe(first.file);
    expect(second.frames).not.toBe(first.frames);
  });
});

// 总指挥 2026-12-29 裁定：怪物图集打包时缩到显示尺寸（图格 × scale，scale 改 1），下载量减半；主角图集不动。
describe("怪物图集缩到显示尺寸（pipeline sprite_atlas_display_scale）", () => {
  const half: Record<string, unknown> = { ...fixtureTable(), cell: [8, 6], anchor: [4, 5], scale: 0.5 };

  it("仓库配置：只对怪物（MON_）图集生效", () => {
    expect(REPO_PIPE.atlasDisplayScalePrefixes).toEqual(["MON_"]);
  });

  it("displayScaled：图格、锚点乘 scale（锚点四舍五入、夹在格内），scale 改 1，尺寸同比缩；其余字段不变", () => {
    const r = displayScaled({ ...half, cell: [448, 448], anchor: [224, 401] }, { width: 16128, height: 3584 });
    expect(r.size).toEqual({ width: 8064, height: 1792 });
    expect(r.table).toMatchObject({ cell: [224, 224], anchor: [112, 201], scale: 1, actions: half.actions });
  });

  it("displayScaled：scale 不小于 1 或没写时原样", () => {
    const t = { ...half, scale: 1 };
    expect(displayScaled(t, SIZE)).toEqual({ table: t, size: SIZE });
    const { scale: _s, ...noScale } = half;
    expect(displayScaled(noScale, SIZE).size).toEqual(SIZE);
  });

  it("displayScaled：图格乘 scale 不是整数时报错", () => {
    expect(() => displayScaled({ ...half, cell: [9, 6] }, SIZE)).toThrow(/整数/u);
  });

  it("纹理上限按缩后的尺寸查：原图超 8192、缩后不超时不报错", () => {
    const wide = { ...half, cell: [448, 448], anchor: [224, 400], actions: { idle: { first: 0, frames: 36, ms: 1200, loop: true } } };
    const size = { width: 36 * 448, height: 8 * 448 };
    expect(validateFrameTable(wide, ATLAS_ID, size).join("\n")).toContain("8192");
    expect(validateFrameTable(wide, ATLAS_ID, size, 0.5)).toEqual([]);
  });

  it("打包：怪物图集按显示尺寸写 WebP 与帧表", async () => {
    const { manifest, errors, out } = await build((art) => writeAtlas(join(art, "sprites"), ATLAS_ID, fixtureAtlasPng(), half), false, REPO_PIPE);
    expect(errors).toEqual([]);
    const e = entryOf(manifest)!;
    expect(e).toMatchObject({ width: SIZE.width / 2, height: SIZE.height / 2 });
    expect(webpInfo(readFileSync(join(out, e.file)))).toMatchObject({ width: SIZE.width / 2, height: SIZE.height / 2 });
    const packed = JSON.parse(readFileSync(join(out, e.frames!), "utf8")) as Record<string, unknown>;
    expect(packed).toMatchObject({ cell: [4, 3], anchor: [2, 2], scale: 1 }); // 锚点 2.5 四舍五入到 3 后夹到格内（≤ 格高 − 1）
  });
});
