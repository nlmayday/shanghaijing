import { mkdtempSync, mkdirSync, readFileSync, writeFileSync, existsSync } from "node:fs";
import { tmpdir } from "node:os";
import { join, resolve } from "node:path";
import { beforeAll, describe, expect, it } from "vitest";
import { parseLicenses } from "./licenses.ts";
import { type Manifest, buildAssets } from "./manifest.ts";
import { collectRegistry, loadExtras } from "./registry.ts";
import { loadPipeline } from "./webp.ts";

// P1-D14: the resource manifest increment of phase P1, built from the real
// data/config, data/assets/registry.yaml and ASSET_LICENSES.csv.

const repoRoot = resolve(import.meta.dirname, "..", "..", "..");
const configDir = join(repoRoot, "data", "config");
const extrasFile = join(repoRoot, "data", "assets", "registry.yaml");
const licensesFile = join(repoRoot, "ASSET_LICENSES.csv");
const FLARE = "FLARE_EMPYREAN_CAMPAIGN";

/** P1-D14: the sword cultivator's 8 skills (04§5.2) plus the basic attack. */
const QMJ_ICONS = ["A0", "A1", "A2", "A3", "S1", "S2", "Q1", "Q2"].map((k) => `SKL_QMJ${k}_DEFAULT_ICON_V001`);
/** P1-C09: the three HUD bitmaps (the other eight are CSS or inline SVG). */
const HUD_ICONS = ["SAFEZONE", "DEATH", "RESPAWN"].map((k) => `UI_${k}_DEFAULT_ICON_V001`);
/** Three Qingqiu normal monsters, the dummy and the sword cultivator. */
const SPRITES = [
  "MON_M101_DEFAULT_SPRITE_V001",
  "MON_M102_DEFAULT_SPRITE_V001",
  "MON_M103_DEFAULT_SPRITE_V001",
  "MON_TESTDUMMY_DEFAULT_SPRITE_V001",
  "CHR_QMJ_DEFAULT_SPRITE_V001",
];
/** Sprites whose own licence row is an original final atlas (18d2ebb0); without art/sprites they still fall back to Flare. */
const FINAL_ATLASES = new Set([
  "MON_M101_DEFAULT_SPRITE_V001",
  "MON_M102_DEFAULT_SPRITE_V001",
  "MON_M103_DEFAULT_SPRITE_V001",
  "MON_M105_DEFAULT_SPRITE_V001",
  "MON_M106_DEFAULT_SPRITE_V001",
  "MON_M107_DEFAULT_SPRITE_V001",
  "MON_M108_DEFAULT_SPRITE_V001",
  "MON_M201_DEFAULT_SPRITE_V001",
  "MON_M202_DEFAULT_SPRITE_V001",
  "MON_M203_DEFAULT_SPRITE_V001",
  "MON_M204_DEFAULT_SPRITE_V001",
  "MON_M205_DEFAULT_SPRITE_V001",
  "CHR_QMJ_DEFAULT_SPRITE_V001",
]);

/** A converted Flare pack with just the sprites the aliases name. */
function fakeFlare(root: string, paths: readonly string[]): string {
  const flare = join(root, "flare");
  mkdirSync(flare, { recursive: true });
  writeFileSync(join(flare, "manifest.json"), JSON.stringify({ tile: { width: 192, height: 96 } }));
  for (const p of paths) {
    mkdirSync(join(flare, p, ".."), { recursive: true });
    writeFileSync(join(flare, p), JSON.stringify({ actions: { stance: { frames: [[[0, 0, 64, 96, 32, 90]]] } } }));
  }
  return flare;
}

type Built = { manifest: Manifest; errors: string[]; out: string };

/**
 * One full build costs 8-10 s of CPU; six tests used to each run their own, so
 * under load a test could pass the 30 s timeout. The tests only read the
 * result, so each variant is built once per file.
 */
const builds = new Map<boolean, Promise<Built>>();
function build(withFlare = true): Promise<Built> {
  let built = builds.get(withFlare);
  if (built === undefined) {
    built = buildOnce(withFlare);
    builds.set(withFlare, built);
  }
  return built;
}

async function buildOnce(withFlare: boolean): Promise<Built> {
  const out = mkdtempSync(join(tmpdir(), "shj-d14-"));
  const extras = loadExtras(extrasFile);
  const ids = [...new Set([...collectRegistry({ configDir }), ...extras.ids])];
  const flareDir = withFlare ? fakeFlare(out, extras.aliases.map((a) => a.path)) : null;
  const art = mkdtempSync(join(tmpdir(), "shj-d14-art-"));
  const result = await buildAssets({ ids, outDir: out, artDir: art, licensesFile, flareDir, aliases: extras.aliases, strict: true, pipeline: { ...loadPipeline(join(repoRoot, "data", "assets", "pipeline.yaml")), atlasDisplayScalePrefixes: [] } });
  return { manifest: result.manifest, errors: result.errors, out };
}

/**
 * The shared builds run in a hook with their own budget, so the per-test 30 s
 * limit covers only the assertions. Before this, the first test paid for the
 * whole build and timed out under heavy machine load (31 s at load ~150).
 * The hook only prepares fixtures (two pack builds), it is not a performance
 * budget: 360 s after it ran out at 180 s twice at load 38–50 (ISS-361,
 * 总指挥 2026-12-27).
 */
const BUILD_BUDGET_MS = 360_000;

describe("P1-D14 resource manifest increment", () => {
  beforeAll(async () => {
    await Promise.all([build(true), build(false)]);
  }, BUILD_BUDGET_MS);

  it("lists every icon, sprite and HUD resource of the phase", async () => {
    const { manifest, errors } = await build();
    expect(errors).toEqual([]);
    const have = new Set(manifest.entries.map((e) => e.id));
    for (const id of [...QMJ_ICONS, ...HUD_ICONS, ...SPRITES]) expect(have.has(id), id).toBe(true);
  });

  it("every ID the configuration refers to is in the manifest, each with a placeholder flag and a licence row", async () => {
    const { manifest, errors } = await build();
    expect(errors).toEqual([]);
    const have = new Map(manifest.entries.map((e) => [e.id, e]));
    for (const id of collectRegistry({ configDir })) expect(have.has(id), id).toBe(true);
    const licenses = parseLicenses(readFileSync(licensesFile, "utf8"));
    for (const e of manifest.entries) {
      expect(typeof e.placeholder, e.id).toBe("boolean");
      expect(licenses.has(e.license), `${e.id} -> ${e.license}`).toBe(true);
    }
  });

  it("icons without art are generated by the placeholder tool from their resource ID", async () => {
    const { manifest, out } = await build();
    for (const id of [...QMJ_ICONS, ...HUD_ICONS]) {
      const e = manifest.entries.find((x) => x.id === id);
      expect(e?.placeholder, id).toBe(true);
      expect(e?.license, id).toBe("SHJ_PLACEHOLDER");
      expect(existsSync(join(out, e?.file ?? "missing")), id).toBe(true);
    }
  });

  it("login key art and the Qingqiu ground atlas are listed as generated placeholders", async () => {
    const { manifest, errors, out } = await build();
    expect(errors).toEqual([]);
    const want: Array<[string, string]> = [
      ["UI_LOGIN_KEYART_ILLUST_V001", "illust"],
      ["ENV_QINGQIU_OUTER_ATLAS_V001", "atlas"],
    ];
    for (const [id, type] of want) {
      const e = manifest.entries.find((x) => x.id === id);
      expect(e, id).toBeDefined();
      expect(e?.type, id).toBe(type);
      expect(e?.placeholder, id).toBe(true);
      expect(e?.license, id).toBe("SHJ_PLACEHOLDER");
      expect(existsSync(join(out, e?.file ?? "missing")), id).toBe(true);
    }
  });

  it("monster, dummy and sword cultivator sprites map to Flare sprites under their own licence rows", async () => {
    const { manifest } = await build();
    const licenses = parseLicenses(readFileSync(licensesFile, "utf8"));
    for (const id of SPRITES) {
      const e = manifest.entries.find((x) => x.id === id);
      expect(e, id).toBeDefined();
      expect(e?.type).toBe("sprite");
      expect(e?.file.startsWith("flare/sprites/"), id).toBe(true);
      expect(e?.placeholder).toBe(true);
      // An ID whose own row is an original final atlas falls back to Flare under a separate Flare row (<ID>@flare).
      const ref = FINAL_ATLASES.has(id) ? `${id}@flare` : id;
      expect(e?.license, id).toBe(ref);
      if (FINAL_ATLASES.has(id)) expect(licenses.get(id)?.generation_tool_model, id).not.toContain("Flare");
      const row = licenses.get(ref);
      expect(row, ref).toBeDefined();
      expect(row?.generation_tool_model, id).toContain("Flare");
      expect(row?.generation_tool_model, id).toContain("CC-BY-SA 3.0");
      expect(licenses.has(FLARE)).toBe(true);
    }
  });

  it("without a Flare pack the mapped sprites fall back to generated placeholders", async () => {
    const { manifest, errors } = await build(false);
    expect(errors).toEqual([]);
    for (const id of SPRITES) {
      const e = manifest.entries.find((x) => x.id === id);
      expect(e?.file, id).toMatch(new RegExp(`^sprites/${id}\\.[0-9a-f]{8}\\.webp$`));
      expect(e?.license, id).toBe("SHJ_PLACEHOLDER");
    }
  });

  it("registers no telegraph image: warning shapes are drawn by the client (DEC-2026-114)", () => {
    const extras = loadExtras(extrasFile);
    expect(extras.ids.filter((id) => id.includes("TELEGRAPH"))).toEqual([]);
    expect(extras.aliases.filter((a) => a.id.includes("TELEGRAPH"))).toEqual([]);
  });
});
