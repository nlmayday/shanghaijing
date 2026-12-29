import { mkdirSync, readFileSync, writeFileSync } from "node:fs";
import { join, resolve } from "node:path";
import { describe, expect, it } from "vitest";
import { LANDMARK_FITS_FILE, type FitSource, loadLandmarkFits, parseLandmarkFits } from "./landmark-fit.ts";
import { buildAssets } from "./manifest.ts";
import { encodePng } from "./png.ts";
import { collectMapResourceIds } from "./registry.ts";
import { tempRoot } from "./testdata.ts";
import { type PipelineConfig, loadPipeline } from "./webp.ts";

const repoRoot = resolve(import.meta.dirname, "..", "..", "..");
// 夹具图集 scale 0.73 不能整数缩放；缩到显示尺寸另在 atlas.test 测，这里按原尺寸打包。
const PIPE: PipelineConfig = { ...loadPipeline(join(repoRoot, "data", "assets", "pipeline.yaml")), atlasDisplayScalePrefixes: [] };

const PLACED = "ENV_W01MOONSHRINE_DEFAULT_LANDMARK_V001";
const LOOSE = "ENV_W01SET_PINEA_LANDMARK_V001";

/** A transparent PNG of the given size (a landmark source image stand-in). */
function blankPng(width: number, height: number): Buffer {
  return encodePng(width, height, new Uint8Array(width * height * 4));
}

/** A temp pack root whose art/map_landmarks holds `images` and whose licence file has a row for each. */
function landmarkRoot(images: Record<string, [number, number]>): ReturnType<typeof tempRoot> {
  const t = tempRoot("shj-fit-");
  const dir = join(t.art, "map_landmarks");
  mkdirSync(dir, { recursive: true });
  for (const [id, [w, h]] of Object.entries(images)) writeFileSync(join(dir, `${id}.png`), blankPng(w, h));
  const rows = Object.keys(images).map((id) => `${id},"tool",No,2026-12-17,"Original"`);
  writeFileSync(t.licensesFile, `${readFileSync(t.licensesFile, "utf8")}\n${rows.join("\n")}`);
  return t;
}

function fit(over: Partial<FitSource> = {}): FitSource {
  return { anchorPx: [20, 25], shadowRadiiM: [1.5, 1], ...over };
}

async function build(t: ReturnType<typeof tempRoot>, fits: ReadonlyMap<string, FitSource>, mapIds: readonly string[] = []) {
  return buildAssets({ pipeline: PIPE, ids: [], outDir: t.out, artDir: t.art, licensesFile: t.licensesFile, flareDir: null, landmarkFits: fits, mapIds: new Set(mapIds) });
}

describe("地标规格写进资源清单（fit）", () => {
  it("writes the fit into the manifest entry, taking srcSizePx from the PNG and srcPxPerM 96 by default", async () => {
    const t = landmarkRoot({ [PLACED]: [40, 30] });
    const result = await build(t, new Map([[PLACED, fit()]]), [PLACED]);
    expect(result.errors).toEqual([]);
    const entry = result.manifest.entries.find((e) => e.id === PLACED);
    expect(entry?.fit).toEqual({ srcSizePx: [40, 30], anchorPx: [20, 25], srcPxPerM: 96, shadowRadiiM: [1.5, 1] });
    const written = JSON.parse(readFileSync(join(t.out, "manifest.json"), "utf8")) as { entries: { id: string; fit?: unknown }[] };
    expect(written.entries.find((e) => e.id === PLACED)?.fit).toEqual(entry?.fit);
  });

  it("keeps srcPxPerM and shadowAlpha when the data file gives them", async () => {
    const t = landmarkRoot({ [PLACED]: [40, 30] });
    const result = await build(t, new Map([[PLACED, fit({ srcPxPerM: 48, shadowAlpha: 0.3 })]]));
    expect(result.manifest.entries.find((e) => e.id === PLACED)?.fit).toEqual({ srcSizePx: [40, 30], anchorPx: [20, 25], srcPxPerM: 48, shadowRadiiM: [1.5, 1], shadowAlpha: 0.3 });
  });

  it("leaves entries without a fit unchanged (no fit field)", async () => {
    const t = landmarkRoot({});
    const result = await buildAssets({ pipeline: PIPE, ids: ["SKL_QMJA1_DEFAULT_ICON_V001"], outDir: t.out, artDir: t.art, licensesFile: t.licensesFile, flareDir: null });
    expect(result.manifest.entries[0]).not.toHaveProperty("fit");
  });

  it.each([
    ["anchor outside the image", fit({ anchorPx: [40, 10] }), "锚点"],
    ["negative anchor", fit({ anchorPx: [-1, 10] }), "锚点"],
    ["srcPxPerM not positive", fit({ srcPxPerM: 0 }), "src_px_per_m"],
    ["a radius not positive", fit({ shadowRadiiM: [1, 0] }), "shadow_radii_m"],
  ])("fails the build on %s, naming the ID", async (_name, bad, word) => {
    const t = landmarkRoot({ [PLACED]: [40, 30] });
    const result = await build(t, new Map([[PLACED, bad]]));
    const text = result.errors.join("\n");
    expect(text).toContain(PLACED);
    expect(text).toContain(word);
    expect(result.manifest.entries.find((e) => e.id === PLACED)).not.toHaveProperty("fit");
  });

  it("fails the build when a map places a landmark image that has no fit", async () => {
    const t = landmarkRoot({ [PLACED]: [40, 30] });
    const result = await build(t, new Map(), [PLACED]);
    expect(result.errors.join("\n")).toContain(PLACED);
  });

  it("only warns about a landmark image no map places yet", async () => {
    const t = landmarkRoot({ [LOOSE]: [40, 30] });
    const result = await build(t, new Map());
    expect(result.errors).toEqual([]);
    expect(result.warnings.join("\n")).toContain(LOOSE);
  });

  it("says nothing about a placed landmark that has no image yet (it stays a placeholder without a fit)", async () => {
    const t = landmarkRoot({});
    const result = await build(t, new Map(), [PLACED]);
    expect(result.errors).toEqual([]);
    expect(result.warnings.join("\n")).not.toContain(PLACED);
  });

  it("warns about a fit whose ID has no image", async () => {
    const t = landmarkRoot({});
    const result = await build(t, new Map([[LOOSE, fit()]]));
    expect(result.errors).toEqual([]);
    expect(result.warnings.join("\n")).toContain(LOOSE);
  });
});

describe("parseLandmarkFits", () => {
  it("reads anchor_px, shadow_radii_m and the optional src_px_per_m / shadow_alpha", () => {
    const fits = parseLandmarkFits(`fits:\n  ${PLACED}: { anchor_px: [1, 2], shadow_radii_m: [3, 4], src_px_per_m: 48, shadow_alpha: 0.5 }\n  ${LOOSE}: { anchor_px: [5, 6], shadow_radii_m: [0.5, 0.25] }\n`, "x.yaml");
    expect(fits.get(PLACED)).toEqual({ anchorPx: [1, 2], shadowRadiiM: [3, 4], srcPxPerM: 48, shadowAlpha: 0.5 });
    expect(fits.get(LOOSE)).toEqual({ anchorPx: [5, 6], shadowRadiiM: [0.5, 0.25] });
  });

  it.each([
    ["a key that is not a landmark resource ID", "fits:\n  SKL_QMJA1_DEFAULT_ICON_V001: { anchor_px: [1, 2], shadow_radii_m: [3, 4] }\n", "SKL_QMJA1_DEFAULT_ICON_V001"],
    ["anchor_px that is not two numbers", `fits:\n  ${PLACED}: { anchor_px: [1], shadow_radii_m: [3, 4] }\n`, "anchor_px"],
    ["missing shadow_radii_m", `fits:\n  ${PLACED}: { anchor_px: [1, 2] }\n`, "shadow_radii_m"],
    ["an unknown field", `fits:\n  ${PLACED}: { anchor_px: [1, 2], shadow_radii_m: [3, 4], anchr: 1 }\n`, "anchr"],
  ])("rejects %s", (_name, text, word) => {
    expect(() => parseLandmarkFits(text, "x.yaml")).toThrow(word);
  });
});

describe("collectMapResourceIds", () => {
  it("collects art_id of markers and of the props list (art_id, corner_art_id), and tolerates maps without props", () => {
    const t = tempRoot("shj-maps-");
    const maps = join(t.root, "maps");
    mkdirSync(join(maps, "w01"), { recursive: true });
    mkdirSync(join(maps, "w02"), { recursive: true });
    writeFileSync(join(maps, "w01", "map.yaml"), `markers:\n  - { id: a, type: LANDMARK, art_id: ${PLACED} }\n`);
    writeFileSync(
      join(maps, "w02", "map.yaml"),
      `props:\n  - { art_id: ${LOOSE} }\n  - { art_id: ENV_W02CAMP_PIERSTRAIGHT_LANDMARK_V001, corner_art_id: ENV_W02CAMP_PIEREND_LANDMARK_V001 }\n`,
    );
    expect([...collectMapResourceIds(maps)].sort()).toEqual([PLACED, "ENV_W02CAMP_PIEREND_LANDMARK_V001", "ENV_W02CAMP_PIERSTRAIGHT_LANDMARK_V001", LOOSE].sort());
  });
});

describe("data/assets/landmark_fits.yaml", () => {
  const fits = loadLandmarkFits(LANDMARK_FITS_FILE);

  it("keeps the four fits render-config.json had, unchanged", () => {
    const config = JSON.parse(readFileSync(join(repoRoot, "web", "src", "world", "render-config.json"), "utf8")) as {
      landmarkArt: { byResource: Record<string, { anchorPx: number[]; srcPxPerM: number; shadowRadiiM: number[] }> };
    };
    const old = Object.entries(config.landmarkArt.byResource);
    expect(old.length).toBeGreaterThanOrEqual(4);
    for (const [id, f] of old) {
      const now = fits.get(id);
      expect(now, id).toBeDefined();
      expect(now?.anchorPx).toEqual(f.anchorPx);
      expect(now?.srcPxPerM ?? 96).toBe(f.srcPxPerM);
      expect(now?.shadowRadiiM).toEqual(f.shadowRadiiM);
    }
  });

  it("has a fit for every landmark image the maps place", () => {
    const placed = [...collectMapResourceIds(join(repoRoot, "data", "maps"))].filter((id) => id.includes("_LANDMARK_V"));
    expect(placed.length).toBeGreaterThan(0);
    expect(placed.filter((id) => !fits.has(id))).toEqual([]);
  });
});
