import { appendFileSync, readFileSync } from "node:fs";
import { join, resolve } from "node:path";
import { describe, expect, it } from "vitest";
import { type BuildResult, buildAssets } from "./manifest.ts";
import { loadExtras } from "./registry.ts";
import { type SpriteAlias, applySpriteAliases, parseSpriteAliases } from "./sprite-alias.ts";
import { ATLAS_ID, fixtureAtlasPng, fixtureTable, tempRoot, writeAtlas } from "./testdata.ts";
import { type PipelineConfig, loadPipeline } from "./webp.ts";

// ISS-369：资源包构建层的精灵别名（docs/architecture/assets.md §7）。

const repoRoot = resolve(import.meta.dirname, "..", "..", "..");
// 夹具图集 scale 0.73 不能整数缩放；缩到显示尺寸另在 atlas.test 测，这里按原尺寸打包。
const PIPE: PipelineConfig = { ...loadPipeline(join(repoRoot, "data", "assets", "pipeline.yaml")), atlasDisplayScalePrefixes: [] };
const DERIVED = "MON_M101SQ999_DEFAULT_SPRITE_V001";
const OTHER = "MON_M101SQ998_DEFAULT_SPRITE_V001";
const ALIAS: SpriteAlias = { id: DERIVED, source: ATLAS_ID };

const base = (id: string) => ({ id, type: "atlas", file: `sprites/${id}.1.webp`, frames: `sprites/${id}.1.json`, width: 48, height: 48, placeholder: false, license: id });

describe("parseSpriteAliases", () => {
  it("reads derived → source rows", () => {
    expect(parseSpriteAliases({ [DERIVED]: ATLAS_ID }, "x.yaml")).toEqual([ALIAS]);
  });
  it("rejects a non-mapping, an illegal ID and a self alias", () => {
    expect(() => parseSpriteAliases([DERIVED], "x.yaml")).toThrow(/sprite_aliases/);
    expect(() => parseSpriteAliases({ nope: ATLAS_ID }, "x.yaml")).toThrow(/不是合法资源 ID/);
    expect(() => parseSpriteAliases({ [DERIVED]: DERIVED }, "x.yaml")).toThrow(/自己/);
  });
  it("the real data file loads and holds the two ISS-369 rows", () => {
    const extras = loadExtras(join(repoRoot, "data", "assets", "registry.yaml"));
    expect(extras.spriteAliases).toContainEqual({ id: "MON_M104SQ106_DEFAULT_SPRITE_V001", source: "MON_M104_DEFAULT_SPRITE_V001" });
    expect(extras.spriteAliases).toContainEqual({ id: "MON_M106SQ105_DEFAULT_SPRITE_V001", source: "MON_M106_DEFAULT_SPRITE_V001" });
  });
});

describe("applySpriteAliases", () => {
  it("adds an entry for the derived ID with the source's file, frame table and licence", () => {
    const { entries, errors } = applySpriteAliases([base(ATLAS_ID)], [ALIAS], new Set());
    expect(errors).toEqual([]);
    const derived = entries.find((e) => e.id === DERIVED)!;
    expect({ ...derived, id: ATLAS_ID }).toEqual(base(ATLAS_ID));
  });
  it("fails when the source is not in the manifest", () => {
    const { errors } = applySpriteAliases([], [ALIAS], new Set());
    expect(errors.join()).toMatch(/不在资源清单/);
  });
  it("rejects chains A→B→C", () => {
    const { errors } = applySpriteAliases([base(ATLAS_ID)], [ALIAS, { id: OTHER, source: DERIVED }], new Set());
    expect(errors.join()).toMatch(/链/);
  });
  it("rejects a derived ID that is also a real asset", () => {
    const { errors } = applySpriteAliases([base(ATLAS_ID)], [ALIAS], new Set([DERIVED]));
    expect(errors.join()).toMatch(/真实资源/);
  });
});

async function build(extra?: (art: string, licensesFile: string) => void, aliases: readonly SpriteAlias[] = [ALIAS]): Promise<BuildResult & { out: string }> {
  const { art, licensesFile, out } = tempRoot("shj-alias-");
  writeAtlas(join(art, "sprites"), ATLAS_ID, fixtureAtlasPng(), fixtureTable());
  extra?.(art, licensesFile);
  const result = await buildAssets({ ids: [ATLAS_ID, DERIVED], outDir: out, artDir: art, licensesFile, flareDir: null, pipeline: PIPE, spriteAliases: aliases });
  return { ...result, out };
}

describe("buildAssets 的精灵别名", () => {
  it("the derived ID points at the same image and frame table as the source; nothing is copied", async () => {
    const { manifest, errors } = await build();
    expect(errors).toEqual([]);
    const source = manifest.entries.find((e) => e.id === ATLAS_ID)!;
    const derived = manifest.entries.find((e) => e.id === DERIVED)!;
    expect(derived.file).toBe(source.file);
    expect(derived.frames).toBe(source.frames);
    expect(derived.width).toBe(source.width);
    expect(derived.placeholder).toBe(source.placeholder);
    expect(manifest.entries.filter((e) => e.file === source.file)).toHaveLength(2);
  });
  it("the written manifest.json has the derived entry and no placeholder file for it", async () => {
    const { out } = await build();
    const written = JSON.parse(readFileSync(join(out, "manifest.json"), "utf8")) as { entries: { id: string; type: string }[] };
    expect(written.entries.filter((e) => e.id === DERIVED).map((e) => e.type)).toEqual(["atlas"]);
  });
  it("a derived ID with final art of its own is a conflict", async () => {
    const { errors } = await build((art, licensesFile) => {
      writeAtlas(join(art, "sprites"), DERIVED, fixtureAtlasPng(5), { ...fixtureTable(), id: DERIVED });
      appendFileSync(licensesFile, `\n${DERIVED},"tool",No,2026-12-16,"Original"\n`);
    });
    expect(errors.join()).toMatch(/真实资源/);
  });
  it("a missing source fails the build", async () => {
    const { errors } = await build(undefined, [{ id: DERIVED, source: "MON_M101SQ777_DEFAULT_SPRITE_V001" }]);
    expect(errors.join()).toMatch(/不在资源清单/);
  });
});
