import { mkdirSync, mkdtempSync, writeFileSync } from "node:fs";
import { tmpdir } from "node:os";
import { join } from "node:path";
import { describe, expect, it } from "vitest";
import { IMMUTABLE_CACHE, REVALIDATE_CACHE, publishPlan } from "./publish.ts";

// P2-D16：资源包上传到对象存储的顺序与缓存头（docs/architecture/assets.md §5）。

function pack(files: readonly string[]): string {
  const root = mkdtempSync(join(tmpdir(), "shj-publish-"));
  for (const f of files) {
    mkdirSync(join(root, f, ".."), { recursive: true });
    writeFileSync(join(root, f), "x");
  }
  return root;
}

const FILES = [
  "manifest.json",
  "licenses.json",
  "icons/SKL_QMJA1_DEFAULT_ICON_V001.0123abcd.webp",
  "sprites/MON_M101_DEFAULT_SPRITE_V001.89abcdef.webp",
  "sprites/MON_M101_DEFAULT_SPRITE_V001.fedcba98.json",
  "icons/UI_KEEP_DEFAULT_ICON_V001.00aa11bb.png",
  "flare/manifest.json",
  "flare/sprites/enemies/goblin.json",
  "flare/sprites/enemies/goblin.webp",
  "skins/xue/manifest.json",
  "skins/xue/licenses.json",
  "skins/xue/sprites/MON_M101_DEFAULT_SPRITE_V001.11223344.webp",
  "skins/xue/sprites/MON_M101_DEFAULT_SPRITE_V001.55667788.json",
  "_wip/qmj/CHR_QMJ_LOCOMOTION_SPRITE_V001.png",
  ".DS_Store",
];

describe("publishPlan", () => {
  const plan = publishPlan(pack(FILES));
  const files = plan.map((p) => p.file);
  const isImage = (f: string): boolean => /\.(webp|png)$/.test(f);

  it("uploads manifest.json last and the skin manifests right before it", () => {
    expect(files.at(-1)).toBe("manifest.json");
    expect(files.at(-2)).toBe("skins/xue/manifest.json");
  });

  it("uploads every image before any frame table or other JSON", () => {
    const lastImage = Math.max(...files.map((f, i) => (isImage(f) ? i : -1)));
    const firstData = files.findIndex((f) => !isImage(f));
    expect(lastImage).toBeLessThan(firstData);
  });

  it("uploads everything except work folders and dot files", () => {
    expect([...files].sort()).toEqual(FILES.filter((f) => !f.startsWith("_wip/") && !f.startsWith(".")).sort());
  });

  it("marks hashed files immutable and the rest revalidated", () => {
    const cache = new Map(plan.map((p) => [p.file, p.cacheControl]));
    expect(cache.get("icons/SKL_QMJA1_DEFAULT_ICON_V001.0123abcd.webp")).toBe(IMMUTABLE_CACHE);
    expect(cache.get("sprites/MON_M101_DEFAULT_SPRITE_V001.fedcba98.json")).toBe(IMMUTABLE_CACHE);
    for (const f of ["manifest.json", "skins/xue/manifest.json", "licenses.json", "flare/sprites/enemies/goblin.webp"]) {
      expect(cache.get(f), f).toBe(REVALIDATE_CACHE);
    }
  });

  it("gives each file its content type", () => {
    const type = new Map(plan.map((p) => [p.file, p.contentType]));
    expect(type.get("manifest.json")).toBe("application/json");
    expect(type.get("icons/SKL_QMJA1_DEFAULT_ICON_V001.0123abcd.webp")).toBe("image/webp");
    expect(type.get("icons/UI_KEEP_DEFAULT_ICON_V001.00aa11bb.png")).toBe("image/png");
  });

  it("refuses a folder without manifest.json", () => {
    expect(() => publishPlan(pack(["icons/a.webp"]))).toThrow(/manifest\.json/);
  });
});
