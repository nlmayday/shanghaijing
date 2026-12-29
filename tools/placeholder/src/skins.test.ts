import { existsSync, mkdirSync, readFileSync, writeFileSync } from "node:fs";
import { join, resolve } from "node:path";
import { describe, expect, it } from "vitest";
import { type BuildResult, type Manifest, buildAssets } from "./manifest.ts";
import { encodePng } from "./png.ts";
import { ATLAS_ID, atlasPng, fixtureAtlasPng, fixtureTable, tempRoot, writeAtlas } from "./testdata.ts";
import { type PipelineConfig, loadPipeline } from "./webp.ts";

// P2-D16：皮肤包 art/_skins/<皮肤名>/ → packs/skins/<皮肤名>/manifest.json（docs/architecture/assets.md §6）。

const repoRoot = resolve(import.meta.dirname, "..", "..", "..");
// 夹具图集 scale 0.73 不能整数缩放；缩到显示尺寸另在 atlas.test 测，这里按原尺寸打包。
const PIPE: PipelineConfig = { ...loadPipeline(join(repoRoot, "data", "assets", "pipeline.yaml")), atlasDisplayScalePrefixes: [] };
const ICON_ID = "SKL_QMJA1_DEFAULT_ICON_V001";
const OTHER_ICON = "SKL_BCDD2_DEFAULT_ICON_V001";

function icon(shade: number): Buffer {
  const rgba = new Uint8Array(16 * 16 * 4);
  for (let i = 0; i < rgba.length; i += 4) rgba.set([shade, 40, 200, 255], i);
  return encodePng(16, 16, rgba);
}

interface SkinBuild extends BuildResult {
  readonly out: string;
}

/** Base art: the fixture atlas; the "xue" skin (from fixtures/atlas/skins/xue) plus whatever `skin` adds. */
async function build(skin: (dir: string) => void, withBaseAtlas = true): Promise<SkinBuild> {
  const { art, licensesFile, out } = tempRoot("shj-skin-");
  if (withBaseAtlas) writeAtlas(join(art, "sprites"), ATLAS_ID, fixtureAtlasPng(), fixtureTable());
  const xue = join(art, "_skins", "xue");
  skin(xue);
  const result = await buildAssets({ ids: [ATLAS_ID, ICON_ID, OTHER_ICON], outDir: out, artDir: art, licensesFile, flareDir: null, pipeline: PIPE });
  return { ...result, out };
}

const fixtureSkin = (xue: string): void => {
  writeAtlas(join(xue, "sprites"), ATLAS_ID, fixtureAtlasPng(90), fixtureTable("xue"));
  mkdirSync(join(xue, "skill_icons"), { recursive: true });
  writeFileSync(join(xue, "skill_icons", `${ICON_ID}.png`), icon(9));
};

const skinManifest = (out: string): Manifest => JSON.parse(readFileSync(join(out, "skins", "xue", "manifest.json"), "utf8")) as Manifest;

describe("皮肤包", () => {
  it("writes skins/<name>/manifest.json with only the overridden IDs, paths relative to the skin folder (P2-C21)", async () => {
    const { errors, out, manifest } = await build(fixtureSkin);
    expect(errors).toEqual([]);
    const skin = skinManifest(out);
    const skinDir = join(out, "skins", "xue");
    expect(skin.version).toBe(1);
    expect(skin.entries.map((e) => e.id).sort()).toEqual([ICON_ID, ATLAS_ID].sort());
    for (const e of skin.entries) {
      expect(e.file.startsWith("skins/"), e.file).toBe(false);
      expect(existsSync(join(skinDir, e.file)), e.file).toBe(true);
      expect(e.placeholder).toBe(false);
      expect(e.license).toBe(`${e.id}@xue`);
    }
    const atlas = skin.entries.find((e) => e.id === ATLAS_ID)!;
    expect(atlas.type).toBe("atlas");
    expect(atlas.frames?.startsWith("sprites/")).toBe(true);
    const packed = JSON.parse(readFileSync(join(skinDir, atlas.frames!), "utf8")) as { image: string };
    expect(`sprites/${packed.image}`).toBe(atlas.file);
    // the base manifest is untouched by the skin
    expect(manifest.entries.find((e) => e.id === ICON_ID)?.placeholder).toBe(true);
    expect(manifest.entries.some((e) => e.file.startsWith("skins/"))).toBe(false);
  });

  it("rejects a skin ID the base manifest does not have", async () => {
    const { errors } = await build((xue) => {
      mkdirSync(join(xue, "skill_icons"), { recursive: true });
      writeFileSync(join(xue, "skill_icons", "SKL_NOPE1_DEFAULT_ICON_V001.png"), icon(1));
    });
    expect(errors.join("\n")).toMatch(/xue.*SKL_NOPE1_DEFAULT_ICON_V001.*基础清单/);
  });

  const specCases: Array<[string, Record<string, unknown>, Buffer, RegExp]> = [
    ["cell", { ...fixtureTable("xue"), cell: [16, 12] }, atlasPng(6, 8, { width: 16, height: 12 }), /cell/],
    ["anchor", { ...fixtureTable("xue"), anchor: [3, 5] }, fixtureAtlasPng(5), /anchor/],
    ["action names", { ...fixtureTable("xue"), actions: { idle: { first: 0, frames: 2, ms: 100, loop: true } } }, fixtureAtlasPng(5), /动作/],
  ];
  it.each(specCases)("rejects a skin atlas whose %s differs from the base", async (_n, table, png, reason) => {
    const { errors } = await build((xue) => writeAtlas(join(xue, "sprites"), ATLAS_ID, png, table));
    expect(errors.join("\n")).toContain(ATLAS_ID);
    expect(errors.join("\n")).toMatch(reason);
  });

  it("rejects a skin atlas over a base that is not an atlas", async () => {
    const { errors } = await build((xue) => writeAtlas(join(xue, "sprites"), ATLAS_ID, fixtureAtlasPng(5), fixtureTable("xue")), false);
    expect(errors.join("\n")).toMatch(new RegExp(`${ATLAS_ID}.*atlas`));
  });

  it("rejects a skin's invalid frame table like a base one", async () => {
    const { errors } = await build((xue) => writeAtlas(join(xue, "sprites"), ATLAS_ID, fixtureAtlasPng(5), { ...fixtureTable("xue"), directions: ["S"] }));
    expect(errors.join("\n")).toMatch(/directions/);
  });

  it("writes no skins/ folder when art/_skins is absent", async () => {
    const { errors, out } = await build(() => undefined);
    expect(errors).toEqual([]);
    expect(existsSync(join(out, "skins"))).toBe(false);
  });
});
