import { mkdirSync, mkdtempSync, readFileSync, writeFileSync } from "node:fs";
import { tmpdir } from "node:os";
import { join, resolve } from "node:path";
import { describe, expect, it } from "vitest";
import { type Manifest, buildAssets } from "./manifest.ts";
import { encodePng } from "./png.ts";
import { CATEGORY_SPECS } from "./resource-id.ts";
import { type PipelineConfig, loadPipeline, parsePipeline, pngSize, toWebp, webpInfo, resolveCwebp } from "./webp.ts";

const repoRoot = resolve(import.meta.dirname, "..", "..", "..");

const CONFIG: PipelineConfig = {
  profiles: {
    background: { maxEdge: 640, mode: "lossy", quality: 75, alphaQuality: 90, method: 4 },
    small: { maxEdge: 64, mode: "lossless", quality: 60, alphaQuality: 100, method: 4 },
  },
  byAssetType: { ILLUST: "background", ICON: "small", ART: "background", PORTRAIT: "background", BUST: "background", EMBLEM: "small", DECOR: "small", GROUND: "background", LANDMARK: "background", SPRITE: "small", TILESET: "small", ATLAS: "background" },
  keepPng: [],
  cellTints: [],
  atlasDisplayScalePrefixes: [],
};

/** Smooth gradient plus deterministic noise; alpha 255 everywhere unless `alpha` says otherwise. */
function image(width: number, height: number, alpha: (x: number, y: number) => number = () => 255): Buffer {
  const rgba = new Uint8Array(width * height * 4);
  let seed = 12345;
  for (let y = 0; y < height; y++) {
    for (let x = 0; x < width; x++) {
      seed = (seed * 1103515245 + 12345) & 0x7fffffff;
      const i = (y * width + x) * 4;
      rgba[i] = (x * 255) / width;
      rgba[i + 1] = (y * 255) / height;
      rgba[i + 2] = 96 + ((seed >> 16) & 15);
      rgba[i + 3] = alpha(x, y);
    }
  }
  return encodePng(width, height, rgba);
}

describe("toWebp", () => {
  it("limits the long edge, keeps the aspect ratio and is smaller than the PNG", () => {
    const png = image(1600, 900);
    const out = toWebp(png, CONFIG.profiles.background!);
    expect(Math.max(out.width, out.height)).toBeLessThanOrEqual(640);
    expect(out.width).toBe(640);
    expect(out.height).toBe(360);
    expect(webpInfo(out.data)).toMatchObject({ width: 640, height: 360 });
    expect(out.data.length).toBeLessThan(png.length / 100);
    expect(out.data.length).toBeLessThan(20_000);
  });

  it("never enlarges an image that is already within the limit", () => {
    const out = toWebp(image(48, 32), CONFIG.profiles.small!);
    expect([out.width, out.height]).toEqual([48, 32]);
  });

  it("keeps transparency, lossy and lossless", () => {
    const hole = (x: number, y: number): number => (x < 40 ? 0 : 255);
    for (const profile of Object.values(CONFIG.profiles)) {
      const out = toWebp(image(200, 120, hole), profile);
      expect(webpInfo(out.data).hasAlpha).toBe(true);
    }
  });

  it("does not invent an alpha channel for opaque images", () => {
    expect(webpInfo(toWebp(image(200, 120), CONFIG.profiles.background!).data).hasAlpha).toBe(false);
  });

  it("fails loudly when cwebp is missing, without falling back", () => {
    expect(() => toWebp(image(8, 8), CONFIG.profiles.small!, "/nonexistent/dir/cwebp")).toThrow(/cwebp/);
    expect(() => resolveCwebp("/nonexistent/dir/cwebp")).toThrow(/cwebp/);
  });

  it("rejects input that is not a PNG", () => {
    expect(() => pngSize(Buffer.from("real art"))).toThrow(/PNG/);
  });
});

describe("素材管线配置 data/assets/pipeline.yaml", () => {
  const config = loadPipeline(join(repoRoot, "data", "assets", "pipeline.yaml"));

  it("gives every asset type a profile", () => {
    for (const type of Object.keys(CATEGORY_SPECS)) expect(config.byAssetType[type], type).toBeDefined();
    for (const name of Object.values(config.byAssetType)) expect(config.profiles[name], name).toBeDefined();
  });

  it("limits backgrounds to 1920 and decor and icons to 512", () => {
    const edge = (type: string): number => config.profiles[config.byAssetType[type]!]!.maxEdge;
    expect(edge("ILLUST")).toBe(1920);
    expect(edge("ICON")).toBe(512);
    expect(edge("DECOR")).toBe(512);
  });

  it("地标上限不低于 1536", () => {
    // 地标源图 1536×1024，按 1024 缩会近看偏糊；单独 profile，不影响地表与图集。
    const profile = config.profiles[config.byAssetType["LANDMARK"]!]!;
    expect(profile.maxEdge).toBeGreaterThanOrEqual(1536);
    expect(profile).toMatchObject({ mode: "lossy", quality: 78, alphaQuality: 90, method: 6 });
  });

  it("never downscales grid textures (atlas, tileset): cells must stay 512 px", () => {
    // 地表图集按格取图（5×2 格、每格 512 像素 = 2560×1024）；缩放会让客户端按格取到图外。
    const edge = (type: string): number => config.profiles[config.byAssetType[type]!]!.maxEdge;
    for (const type of ["ATLAS", "GROUND", "SPRITE", "TILESET"]) {
      expect(edge(type), type).toBeGreaterThanOrEqual(4096);
    }
  });

  it("keeps a grid texture's size when converting (atlas before = after)", () => {
    const profile = config.profiles[config.byAssetType["ATLAS"]!]!;
    const out = toWebp(image(2560, 1024), profile);
    expect([out.width, out.height]).toEqual([2560, 1024]);
    expect(webpInfo(out.data)).toMatchObject({ width: 2560, height: 1024 });
  });

  it("encodes sprite atlases (art/sprites) lossless and never scales them (P2-D16)", () => {
    expect(config.spriteAtlas).toMatchObject({ mode: "lossless" });
    expect(config.spriteAtlas?.maxEdge).toBeGreaterThanOrEqual(16383);
    expect(() => parsePipeline("profiles: {a: {max_edge: 8, mode: lossy, quality: 80}}\nasset_types: {ICON: a}\nsprite_atlas: a\n", "x.yaml")).toThrow(/sprite_atlas/);
  });

  it("states a reason for every PNG exception", () => {
    for (const e of config.keepPng) expect(e.reason.length, e.id).toBeGreaterThan(0);
  });

  it("rejects a bad profile", () => {
    expect(() => parsePipeline("profiles: {a: {max_edge: 0, mode: lossy, quality: 80}}\nasset_types: {ICON: a}\n", "x.yaml")).toThrow(/max_edge/);
    expect(() => parsePipeline("profiles: {a: {max_edge: 8, mode: lossy, quality: 80}}\nasset_types: {ICON: b}\n", "x.yaml")).toThrow(/b/);
  });
});

describe("buildAssets 输出 WebP", () => {
  const licensesCsv = [
    "resource_id,generation_tool_model,manual_modification,date,originality_statement",
    'UI_LOGIN_KEYART_ILLUST_V001,"tool",No,2026-12-02,"Original"',
    'SKL_QMJA1_DEFAULT_ICON_V001,"tool",No,2026-12-02,"Original"',
    'SHJ_PLACEHOLDER,"tools/placeholder",No,2026-11-28,"Original generated placeholder"',
  ].join("\n");

  async function build(keepPng: PipelineConfig["keepPng"] = []): Promise<{ manifest: Manifest; out: string; errors: string[] }> {
    const root = mkdtempSync(join(tmpdir(), "shj-webp-"));
    const art = join(root, "art");
    mkdirSync(join(art, "ui_illust"), { recursive: true });
    writeFileSync(join(art, "ui_illust", "UI_LOGIN_KEYART_ILLUST_V001.png"), image(1600, 900));
    const licensesFile = join(root, "licenses.csv");
    writeFileSync(licensesFile, licensesCsv);
    const out = join(root, "packs");
    const result = await buildAssets({
      ids: ["UI_LOGIN_KEYART_ILLUST_V001", "SKL_QMJA1_DEFAULT_ICON_V001"],
      outDir: out,
      artDir: art,
      licensesFile,
      flareDir: null,
      pipeline: { ...CONFIG, keepPng },
    });
    return { manifest: result.manifest, out, errors: result.errors };
  }

  it("lists no .png except the whitelist, and the files are WebP of the stated size", async () => {
    const { manifest, out, errors } = await build();
    expect(errors).toEqual([]);
    expect(manifest.entries.filter((e) => e.file.endsWith(".png"))).toEqual([]);
    for (const e of manifest.entries) {
      expect(e.file.endsWith(".webp"), e.file).toBe(true);
      const info = webpInfo(readFileSync(join(out, e.file)));
      expect([info.width, info.height], e.id).toEqual([e.width, e.height]);
      expect(Math.max(e.width, e.height), e.id).toBeLessThanOrEqual(640);
    }
    const key = manifest.entries.find((e) => e.id === "UI_LOGIN_KEYART_ILLUST_V001");
    expect(key).toMatchObject({ width: 640, height: 360, placeholder: false });
    expect(key?.file).toMatch(/^illusts\/UI_LOGIN_KEYART_ILLUST_V001\.[0-9a-f]{8}\.webp$/);
  });

  it("keeps a whitelisted resource as PNG", async () => {
    const { manifest } = await build([{ id: "SKL_QMJA1_DEFAULT_ICON_V001", reason: "test" }]);
    const icon = manifest.entries.find((e) => e.id === "SKL_QMJA1_DEFAULT_ICON_V001");
    expect(icon?.file).toMatch(/^icons\/SKL_QMJA1_DEFAULT_ICON_V001\.[0-9a-f]{8}\.png$/);
  });
});
