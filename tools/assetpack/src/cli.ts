import { execFile } from "node:child_process";
import { existsSync } from "node:fs";
import { resolve } from "node:path";
import { parseArgs, promisify } from "node:util";
import { buildPack, cleanableOutDir } from "./pack.ts";

const run = promisify(execFile);
const repoRoot = resolve(import.meta.dirname, "..", "..", "..");

/**
 * Where the flare-game checkout is: SHJ_FLARE_DIR, else the reference
 * project's copy under SHJ_REF_DIR. Only Flare is read (docs/tasks/README.md §8).
 */
export function flareSource(env: NodeJS.ProcessEnv): string | null {
  if (env.SHJ_FLARE_DIR) return resolve(env.SHJ_FLARE_DIR);
  if (env.SHJ_REF_DIR) return resolve(env.SHJ_REF_DIR, "_reference", "flare-game");
  return null;
}

/** Generated, never committed: web/public/packs is in .gitignore. */
const DEFAULT_OUT = resolve(repoRoot, "web", "public", "packs", "flare");
const DEFAULT_QUALITY = 82;
/** Mods to layer, earliest first. */
const MODS = ["fantasycore", "empyrean_campaign"];
const TILESETS = ["grassland"];

async function sourceRevision(sourceRoot: string): Promise<string> {
  const { stdout } = await run("git", ["-C", sourceRoot, "rev-parse", "HEAD"]);
  return stdout.trim();
}

function parseQuality(text: string): number {
  const quality = Number(text);
  if (!Number.isInteger(quality) || quality < 1 || quality > 100) {
    throw new Error(`--quality must be a whole number from 1 to 100, got "${text}"`);
  }
  return quality;
}

async function main(): Promise<void> {
  const { values } = parseArgs({
    options: {
      source: { type: "string" },
      out: { type: "string", default: DEFAULT_OUT },
      quality: { type: "string", default: String(DEFAULT_QUALITY) },
      // Deletes files under the pack that the new manifest does not list.
      clean: { type: "boolean", default: false },
    },
  });
  const source = values.source ? resolve(values.source) : flareSource(process.env);
  if (!source || !existsSync(source)) {
    throw new Error("找不到 Flare 素材：设置 SHJ_FLARE_DIR（flare-game 的检出目录）或 SHJ_REF_DIR");
  }
  const outDir = resolve(values.out);
  if (values.clean && !cleanableOutDir(outDir)) {
    throw new Error(`--clean only works on a pack folder under web/public/packs, not ${outDir}`);
  }
  let converted = 0;
  let removed = 0;
  const manifest = await buildPack({
    sourceRoot: source,
    mods: MODS,
    outDir,
    clean: values.clean,
    commit: await sourceRevision(source),
    tilesets: TILESETS,
    quality: parseQuality(values.quality),
    log: (line) => {
      if (line.startsWith("convert")) converted += 1;
      else if (line.startsWith("removed")) removed += 1;
      else process.stdout.write(`${line}\n`);
    },
  });
  const layers = Object.values(manifest.heroes).reduce((sum, names) => sum + names.length, 0);
  if (removed > 0) process.stdout.write(`removed ${removed} files the manifest does not list\n`);
  process.stdout.write(`converted ${converted} files; ${layers} hero layers, ${manifest.enemies.length} enemies, ${manifest.sounds.length} sounds\n`);
}

if (import.meta.main) {
  main().catch((error: unknown) => {
    process.stderr.write(`assetpack failed: ${error instanceof Error ? error.message : String(error)}\n`);
    process.exitCode = 1;
  });
}
