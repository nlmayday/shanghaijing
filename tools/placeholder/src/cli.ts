import { existsSync, readFileSync, writeFileSync } from "node:fs";
import { join, resolve } from "node:path";
import { parseArgs } from "node:util";
import { CATALOG_FILE, buildCatalog, catalogCsv, statusCounts } from "./catalog.ts";
import { loadLandmarkFits } from "./landmark-fit.ts";
import { DEFAULT_OUT, MANIFEST_FILE, type Manifest, buildAssets, placeholderReport, strictFromEnv } from "./manifest.ts";
import { publishPlan } from "./publish.ts";
import { collectMapResourceIds, collectRegistry, loadExtras } from "./registry.ts";
import { loadPipeline, resolveCwebp } from "./webp.ts";

const repoRoot = resolve(import.meta.dirname, "..", "..", "..");

/**
 *   node src/cli.ts build    占位图、正式图替换、Flare 精灵 → web/public/packs/manifest.json（make assets）
 *   node src/cli.ts report   列出还是占位的资源（make assets-report）
 *   node src/cli.ts catalog  资源总表 art/CATALOG.csv：每个资源 ID 的中文名、用处、状态与文件位置（make asset-catalog，只在本机）
 *   node src/cli.ts plan     资源包上传对象存储的顺序与缓存头（deploy/publish_packs.sh）
 */
async function main(): Promise<void> {
  const { positionals, values } = parseArgs({
    allowPositionals: true,
    options: {
      config: { type: "string", default: join(repoRoot, "data", "config") },
      maps: { type: "string", default: join(repoRoot, "data", "maps") },
      fixture: { type: "string", default: join(import.meta.dirname, "..", "fixtures", "registry.yaml") },
      out: { type: "string", default: DEFAULT_OUT },
      art: { type: "string", default: join(repoRoot, "art") },
      licenses: { type: "string", default: join(repoRoot, "ASSET_LICENSES.csv") },
      extras: { type: "string", default: join(repoRoot, "data", "assets", "registry.yaml") },
      pipeline: { type: "string", default: join(repoRoot, "data", "assets", "pipeline.yaml") },
      fits: { type: "string", default: join(repoRoot, "data", "assets", "landmark_fits.yaml") },
      locales: { type: "string", default: join(repoRoot, "web", "src", "i18n", "locales") },
    },
  });
  const out = resolve(values.out);
  if (positionals[0] === "build") {
    const extras = loadExtras(values.extras);
    const ids = [...new Set([...collectRegistry({ configDir: values.config, mapsDir: values.maps, fixture: values.fixture }), ...extras.ids])];
    const flareDir = join(out, "flare");
    if (!existsSync(join(flareDir, MANIFEST_FILE))) process.stdout.write("没有 Flare 资源包（tools/assetpack 未运行），清单里不含精灵与地表\n");
    const strict = strictFromEnv(process.env);
    const pipeline = loadPipeline(values.pipeline);
    resolveCwebp(); // fail before writing anything when cwebp is missing
    const landmarkFits = loadLandmarkFits(values.fits);
    const mapIds = collectMapResourceIds(values.maps);
    const result = await buildAssets({ ids, outDir: out, artDir: values.art, licensesFile: values.licenses, flareDir, strict, aliases: extras.aliases, spriteAliases: extras.spriteAliases, pipeline, landmarkFits, mapIds });
    for (const w of result.warnings) process.stdout.write(`警告  ${w}\n`);
    for (const e of result.errors) process.stdout.write(`错误  ${e}\n`);
    if (!strict && result.warnings.length > 0) process.stdout.write("（开发模式：未登记许可的图已跳过；ASSETS_STRICT=1 时这些是错误）\n");
    const report = placeholderReport(result.manifest);
    process.stdout.write(`资源清单：${report.total} 项，其中占位 ${report.placeholders.length} 项 → ${join(out, MANIFEST_FILE)}\n`);
    if (result.errors.length > 0) process.exitCode = 1;
    return;
  }
  if (positionals[0] === "catalog") {
    writeCatalog(values, out);
    return;
  }
  if (positionals[0] === "plan") {
    // deploy/publish_packs.sh 读：一行一个文件，按上传顺序；字段以制表符分隔：文件、Cache-Control、Content-Type。
    for (const u of publishPlan(out)) process.stdout.write(`${u.file}\t${u.cacheControl}\t${u.contentType}\n`);
    return;
  }
  if (positionals[0] === "report") {
    const file = join(out, MANIFEST_FILE);
    if (!existsSync(file)) throw new Error("没有资源清单：先执行 make assets");
    const report = placeholderReport(JSON.parse(readFileSync(file, "utf8")) as Manifest);
    for (const id of report.placeholders) process.stdout.write(`占位  ${id}\n`);
    process.stdout.write(`共 ${report.total} 项资源，${report.placeholders.length} 项是占位\n`);
    return;
  }
  throw new Error("用法：cli.ts build|report|catalog|plan");
}

interface CatalogArgs {
  readonly config: string;
  readonly maps: string;
  readonly extras: string;
  readonly locales: string;
  readonly art: string;
}

/** art/ is only on the dev machine: without it there is nowhere to write, so the table is skipped. */
function writeCatalog(values: CatalogArgs, out: string): void {
  const artDir = resolve(values.art);
  if (!existsSync(artDir)) {
    process.stdout.write("没有 art/ 目录（只在开发机上）：跳过资源总表\n");
    return;
  }
  const rows = buildCatalog({ root: repoRoot, configDir: values.config, mapsDir: values.maps, extrasFile: values.extras, localesDir: values.locales, artDir, packDir: out });
  writeFileSync(join(artDir, CATALOG_FILE), catalogCsv(rows));
  const counts = [...statusCounts(rows)].map(([s, n]) => `${s} ${n}`).join("，");
  process.stdout.write(`资源总表：${rows.length} 项（${counts}）→ art/${CATALOG_FILE}\n`);
}

main().catch((error: unknown) => {
  process.stderr.write(`${error instanceof Error ? error.message : String(error)}\n`);
  process.exitCode = 1;
});
