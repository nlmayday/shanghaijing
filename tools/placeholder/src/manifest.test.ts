import { execFileSync } from "node:child_process";
import { mkdtempSync, mkdirSync, writeFileSync, existsSync, readFileSync } from "node:fs";
import { tmpdir } from "node:os";
import { join, resolve } from "node:path";
import { describe, expect, it } from "vitest";
import { parseLicenses } from "./licenses.ts";
import { DEFAULT_OUT, type Manifest, type ManifestEntry, buildAssets, placeholderReport, strictFromEnv, validateManifest } from "./manifest.ts";
import { encodePng } from "./png.ts";
import { collectRegistry } from "./registry.ts";
import { type PipelineConfig, loadPipeline } from "./webp.ts";

const repoRoot = resolve(import.meta.dirname, "..", "..", "..");
// 夹具图集 scale 0.73 不能整数缩放；缩到显示尺寸另在 atlas.test 测，这里按原尺寸打包。
const PIPE: PipelineConfig = { ...loadPipeline(join(repoRoot, "data", "assets", "pipeline.yaml")), atlasDisplayScalePrefixes: [] };

/** A small opaque PNG whose pixels depend on `shade`. */
function tinyPng(shade: number): Buffer {
  const rgba = new Uint8Array(16 * 16 * 4);
  for (let i = 0; i < rgba.length; i += 4) rgba.set([shade, (i / 4) * 3, 255 - shade, 255], i);
  return encodePng(16, 16, rgba);
}

const LICENSES_CSV = [
  "resource_id,generation_tool_model,manual_modification,date,originality_statement",
  'SKL_QMJA1_DEFAULT_ICON_V001,"tool",No,2026-11-28,"Original"',
  'SHJ_PLACEHOLDER,"tools/placeholder",No,2026-11-28,"Original generated placeholder"',
  'FLARE_EMPYREAN_CAMPAIGN,"Flare",Converted,2026-11-28,"CC-BY-SA-3.0"',
].join("\n");

function entry(over: Partial<ManifestEntry> = {}): ManifestEntry {
  return {
    id: "SKL_QMJA1_DEFAULT_ICON_V001",
    type: "icon",
    file: "icons/SKL_QMJA1_DEFAULT_ICON_V001.png",
    width: 512,
    height: 512,
    placeholder: true,
    license: "SHJ_PLACEHOLDER",
    ...over,
  };
}

function packWith(entries: ManifestEntry[]): { root: string; manifest: Manifest } {
  const root = mkdtempSync(join(tmpdir(), "shj-pack-"));
  for (const e of entries) {
    if (typeof e.file !== "string") continue;
    mkdirSync(join(root, e.file, ".."), { recursive: true });
    writeFileSync(join(root, e.file), "x");
  }
  return { root, manifest: { version: 1, entries } };
}

describe("validateManifest", () => {
  const licenses = parseLicenses(LICENSES_CSV);

  it("accepts complete entries", () => {
    const { root, manifest } = packWith([entry()]);
    expect(validateManifest(manifest, root, licenses)).toEqual([]);
  });

  it.each(["id", "type", "file", "width", "height", "placeholder", "license"] as const)("rejects an entry without %s", (field) => {
    const broken = { ...entry() } as Record<string, unknown>;
    delete broken[field];
    const { root } = packWith([entry()]);
    const errors = validateManifest({ version: 1, entries: [broken as unknown as ManifestEntry] }, root, licenses);
    expect(errors.join("\n")).toContain(field);
  });

  it("rejects a file that is not there", () => {
    const { root } = packWith([]);
    const errors = validateManifest({ version: 1, entries: [entry()] }, root, licenses);
    expect(errors.join("\n")).toContain("不存在");
  });

  it("rejects a license reference ASSET_LICENSES.csv does not have (ART-AT-012)", () => {
    const { root, manifest } = packWith([entry({ license: "SOMEWHERE_ON_THE_WEB" })]);
    expect(validateManifest(manifest, root, licenses).join("\n")).toContain("ASSET_LICENSES.csv");
  });

  it("rejects duplicate IDs", () => {
    const { root, manifest } = packWith([entry(), entry()]);
    expect(validateManifest(manifest, root, licenses).join("\n")).toContain("重复");
  });
});

describe("collectRegistry", () => {
  it("finds resource IDs anywhere in the config YAML", () => {
    const dir = mkdtempSync(join(tmpdir(), "shj-cfg-"));
    mkdirSync(join(dir, "skill"));
    writeFileSync(
      join(dir, "skill", "skills.yaml"),
      "table: skills\nrows:\n  - id: qmj_a1\n    icon_id: SKL_QMJA1_DEFAULT_ICON_V001\n    tags: [EQP_EQHSWRIST_DEFAULT_ICON_V001, not_an_id]\n",
    );
    expect(collectRegistry({ configDir: dir })).toEqual(["EQP_EQHSWRIST_DEFAULT_ICON_V001", "SKL_QMJA1_DEFAULT_ICON_V001"]);
  });

  it("also collects resource IDs from map sources (marker art_id)", () => {
    const config = mkdtempSync(join(tmpdir(), "shj-cfg-"));
    writeFileSync(join(config, "a.yaml"), "rows:\n  - icon_id: SKL_QMJA1_DEFAULT_ICON_V001\n");
    const maps = mkdtempSync(join(tmpdir(), "shj-maps-"));
    mkdirSync(join(maps, "w01"));
    writeFileSync(
      join(maps, "w01", "map.yaml"),
      "markers:\n  - {id: lm_a, marker_type: LANDMARK, art_id: ENV_W01MOONSHRINE_DEFAULT_LANDMARK_V001}\n",
    );
    expect(collectRegistry({ configDir: config, mapsDir: maps })).toEqual([
      "ENV_W01MOONSHRINE_DEFAULT_LANDMARK_V001",
      "SKL_QMJA1_DEFAULT_ICON_V001",
    ]);
  });

  it("falls back to the fixture registry when the config has none", () => {
    const empty = mkdtempSync(join(tmpdir(), "shj-cfg-"));
    const ids = collectRegistry({ configDir: empty, fixture: join(import.meta.dirname, "..", "fixtures", "registry.yaml") });
    expect(ids.length).toBeGreaterThan(0);
    for (const kind of ["SKL_", "EQP_", "SOL_"]) expect(ids.some((id) => id.startsWith(kind))).toBe(true);
  });
});

describe("buildAssets", () => {
  function setup(): { out: string; art: string; licensesFile: string } {
    const base = mkdtempSync(join(tmpdir(), "shj-assets-"));
    const art = join(base, "art");
    mkdirSync(join(art, "skill_icons"), { recursive: true });
    const licensesFile = join(base, "ASSET_LICENSES.csv");
    writeFileSync(licensesFile, LICENSES_CSV);
    return { out: join(base, "out"), art, licensesFile };
  }

  it("generates placeholders, swaps in art that exists, and counts what is still a placeholder", async () => {
    const { out, art, licensesFile } = setup();
    writeFileSync(join(art, "skill_icons", "SKL_QMJA1_DEFAULT_ICON_V001.png"), tinyPng(2));
    const result = await buildAssets({ pipeline: PIPE,
      ids: ["SKL_QMJA1_DEFAULT_ICON_V001", "SKL_BCDD2_DEFAULT_ICON_V001", "SOL_QIONGQI_DEFAULT_ICON_V001"],
      outDir: out,
      artDir: art,
      licensesFile,
      flareDir: null,
    });
    expect(result.errors).toEqual([]);
    const byId = new Map(result.manifest.entries.map((e) => [e.id, e]));
    expect(byId.get("SKL_QMJA1_DEFAULT_ICON_V001")).toMatchObject({ placeholder: false, license: "SKL_QMJA1_DEFAULT_ICON_V001" });
    expect(byId.get("SKL_BCDD2_DEFAULT_ICON_V001")).toMatchObject({ placeholder: true, license: "SHJ_PLACEHOLDER" });
    expect(existsSync(join(out, "manifest.json"))).toBe(true);
    const written = JSON.parse(readFileSync(join(out, "manifest.json"), "utf8")) as Manifest;
    expect(written.entries).toHaveLength(3);
    const report = placeholderReport(written);
    expect(report.placeholders).toEqual(["SKL_BCDD2_DEFAULT_ICON_V001", "SOL_QIONGQI_DEFAULT_ICON_V001"]);
    expect(report.total).toBe(3);
  });

  it("lists the converted Flare sprites by resource ID, as placeholders under the Flare license", async () => {
    const { out, art, licensesFile } = setup();
    const flare = join(out, "flare");
    mkdirSync(join(flare, "sprites", "enemies"), { recursive: true });
    mkdirSync(join(flare, "tilesets"), { recursive: true });
    writeFileSync(
      join(flare, "manifest.json"),
      JSON.stringify({ tile: { width: 192, height: 96 }, enemies: ["goblin_elite"], tilesets: ["grassland"] }),
    );
    writeFileSync(
      join(flare, "sprites", "enemies", "goblin_elite.json"),
      JSON.stringify({ actions: { stance: { frames: [[[0, 0, 120, 90, 60, 80], [0, 0, 100, 140, 50, 120]]] } } }),
    );
    writeFileSync(join(flare, "tilesets", "grassland.json"), "{}");
    const result = await buildAssets({ pipeline: PIPE, ids: [], outDir: out, artDir: art, licensesFile, flareDir: flare });
    expect(result.errors).toEqual([]);
    expect(result.manifest.entries).toEqual([
      { id: "MON_FLAREGOBLINELITE_DEFAULT_SPRITE_V001", type: "sprite", file: "flare/sprites/enemies/goblin_elite.json", width: 120, height: 140, placeholder: true, license: "FLARE_EMPYREAN_CAMPAIGN" },
      { id: "ENV_FLAREGRASSLAND_DEFAULT_TILESET_V001", type: "tileset", file: "flare/tilesets/grassland.json", width: 192, height: 96, placeholder: true, license: "FLARE_EMPYREAN_CAMPAIGN" },
    ]);
  });

  it("stamps a build hash that changes whenever any packed file changes (C-line request for P0-C06)", async () => {
    const { out, art, licensesFile } = setup();
    const ids = ["SKL_QMJA1_DEFAULT_ICON_V001", "SKL_BCDD2_DEFAULT_ICON_V001"];
    writeFileSync(join(art, "skill_icons", "SKL_QMJA1_DEFAULT_ICON_V001.png"), tinyPng(3));
    const first = await buildAssets({ pipeline: PIPE, ids, outDir: out, artDir: art, licensesFile, flareDir: null });
    const again = await buildAssets({ pipeline: PIPE, ids, outDir: out, artDir: art, licensesFile, flareDir: null });
    expect(first.manifest.build).toMatch(/^[0-9a-f]{16}$/);
    expect(again.manifest.build).toBe(first.manifest.build);
    writeFileSync(join(art, "skill_icons", "SKL_QMJA1_DEFAULT_ICON_V001.png"), tinyPng(200));
    const changed = await buildAssets({ pipeline: PIPE, ids, outDir: out, artDir: art, licensesFile, flareDir: null });
    expect(changed.manifest.build).not.toBe(first.manifest.build);
    const written = JSON.parse(readFileSync(join(out, "manifest.json"), "utf8")) as Manifest;
    expect(written.build).toBe(changed.manifest.build);
  });

  it("in strict mode fails when art has no row in ASSET_LICENSES.csv (ART-AT-012)", async () => {
    const { out, art, licensesFile } = setup();
    writeFileSync(join(art, "skill_icons", "SKL_BCDD2_DEFAULT_ICON_V001.png"), tinyPng(1));
    const result = await buildAssets({ pipeline: PIPE, ids: ["SKL_BCDD2_DEFAULT_ICON_V001"], outDir: out, artDir: art, licensesFile, flareDir: null, strict: true });
    expect(result.errors.join("\n")).toContain("SKL_BCDD2_DEFAULT_ICON_V001");
  });

  it("by default skips unlicensed art with a warning and keeps the placeholder (decision d7)", async () => {
    const { out, art, licensesFile } = setup();
    writeFileSync(join(art, "skill_icons", "SKL_BCDD2_DEFAULT_ICON_V001.png"), tinyPng(1));
    mkdirSync(join(art, "landmarks"), { recursive: true });
    writeFileSync(join(art, "landmarks", "ENV_W01_DEFAULT_GROUND_V001.png"), Buffer.from("unlicensed, not registered"));
    const result = await buildAssets({ pipeline: PIPE, ids: ["SKL_BCDD2_DEFAULT_ICON_V001"], outDir: out, artDir: art, licensesFile, flareDir: null });
    expect(result.errors).toEqual([]);
    expect(result.warnings.join("\n")).toContain("SKL_BCDD2_DEFAULT_ICON_V001");
    expect(result.warnings.join("\n")).toContain("ENV_W01_DEFAULT_GROUND_V001");
    expect(result.manifest.entries).toEqual([
      expect.objectContaining({ id: "SKL_BCDD2_DEFAULT_ICON_V001", placeholder: true, license: "SHJ_PLACEHOLDER" }),
    ]);
  });

  it("never scans art folders starting with an underscore", async () => {
    const { out, art, licensesFile } = setup();
    for (const dir of ["_wip", "_mail", "_style_candidates"]) {
      mkdirSync(join(art, dir), { recursive: true });
      writeFileSync(join(art, dir, "SOL_QIONGQI_DEFAULT_ICON_V001.png"), Buffer.from("wip"));
    }
    const result = await buildAssets({ pipeline: PIPE, ids: [], outDir: out, artDir: art, licensesFile, flareDir: null, strict: true });
    expect(result.errors).toEqual([]);
    expect(result.warnings).toEqual([]);
    expect(result.manifest.entries).toEqual([]);
  });
});

describe("strictFromEnv", () => {
  it("is strict only when ASSETS_STRICT=1", () => {
    expect(strictFromEnv({ ASSETS_STRICT: "1" })).toBe(true);
    expect(strictFromEnv({ ASSETS_STRICT: "0" })).toBe(false);
    expect(strictFromEnv({})).toBe(false);
  });
});

describe("output location", () => {
  it("writes into a directory git does not track", () => {
    expect(DEFAULT_OUT.startsWith(repoRoot)).toBe(true);
    // check-ignore exits 0 only when git ignores the path; otherwise execFileSync throws.
    expect(() => execFileSync("git", ["-C", repoRoot, "check-ignore", "-q", join(DEFAULT_OUT, "manifest.json")], { stdio: "pipe" })).not.toThrow();
  });
});
