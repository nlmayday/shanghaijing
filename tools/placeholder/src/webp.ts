import { execFileSync } from "node:child_process";
import { existsSync, mkdtempSync, readFileSync, rmSync, writeFileSync } from "node:fs";
import { tmpdir } from "node:os";
import { delimiter, join } from "node:path";
import { parse as parseYaml } from "yaml";
import { type CellTint, parseCellTints } from "./cell-tint.ts";
import { CATEGORY_SPECS } from "./resource-id.ts";

/**
 * Bitmap to WebP for the asset pack. The knobs live in data/assets/pipeline.yaml;
 * the encoder is the system cwebp (no npm or Go dependency). A missing cwebp is an
 * error, never a silent skip or a PNG fallback.
 */

export interface Profile {
  /** Longest edge in pixels; larger images are scaled down, smaller ones stay as they are. */
  readonly maxEdge: number;
  readonly mode: "lossy" | "lossless";
  /** Lossy quality 0-100; in lossless mode the compression effort 0-100. */
  readonly quality: number;
  /** Quality of the alpha plane in lossy mode, 0-100. */
  readonly alphaQuality: number;
  /** cwebp -m, 0 (fast) to 6 (smallest). */
  readonly method: number;
}

export interface PngException {
  readonly id: string;
  readonly reason: string;
}

export interface PipelineConfig {
  readonly profiles: Readonly<Record<string, Profile>>;
  /** Asset type (ICON, ILLUST, ...) to profile name. */
  readonly byAssetType: Readonly<Record<string, string>>;
  /** Resources that must stay PNG, each with its reason. */
  readonly keepPng: readonly PngException[];
  /** Sequence-frame atlases from art/sprites (P2-D16): must be lossless; never scaled. */
  readonly spriteAtlas?: Profile;
  /** Grid atlases whose cells are recoloured at pack time until redrawn art arrives. */
  readonly cellTints: readonly CellTint[];
  /** 打包时缩到显示尺寸的图集 ID 前缀（sprite_atlas_display_scale.id_prefixes，总指挥 2026-12-29）；没写为空。 */
  readonly atlasDisplayScalePrefixes: readonly string[];
}

export interface WebpImage {
  readonly data: Buffer;
  readonly width: number;
  readonly height: number;
  readonly hasAlpha: boolean;
}

const isRecord = (v: unknown): v is Record<string, unknown> => typeof v === "object" && v !== null && !Array.isArray(v);

function intIn(v: unknown, lo: number, hi: number, what: string): number {
  if (typeof v !== "number" || !Number.isInteger(v) || v < lo || v > hi) throw new Error(`${what} 必须是 ${lo}-${hi} 的整数`);
  return v;
}

export function parsePipeline(text: string, file: string): PipelineConfig {
  const doc: unknown = parseYaml(text);
  if (!isRecord(doc) || !isRecord(doc.profiles) || !isRecord(doc.asset_types)) throw new Error(`${file}: 需要 profiles 和 asset_types`);
  const profiles: Record<string, Profile> = {};
  for (const [name, raw] of Object.entries(doc.profiles)) {
    if (!isRecord(raw)) throw new Error(`${file}: profile ${name} 必须是映射`);
    const where = `${file}: profile ${name}`;
    if (raw.mode !== "lossy" && raw.mode !== "lossless") throw new Error(`${where} 的 mode 只能是 lossy 或 lossless`);
    profiles[name] = {
      maxEdge: intIn(raw.max_edge, 1, 16384, `${where} 的 max_edge`),
      mode: raw.mode,
      quality: intIn(raw.quality, 0, 100, `${where} 的 quality`),
      alphaQuality: intIn(raw.alpha_quality ?? 100, 0, 100, `${where} 的 alpha_quality`),
      method: intIn(raw.method ?? 4, 0, 6, `${where} 的 method`),
    };
  }
  const byAssetType: Record<string, string> = {};
  for (const [type, name] of Object.entries(doc.asset_types)) {
    if (typeof name !== "string" || !profiles[name]) throw new Error(`${file}: 资源类型 ${type} 引用了不存在的 profile ${String(name)}`);
    byAssetType[type] = name;
  }
  const keepPng: PngException[] = [];
  const keep = doc.keep_png ?? [];
  if (!Array.isArray(keep)) throw new Error(`${file}: keep_png 必须是列表`);
  for (const item of keep) {
    if (!isRecord(item) || typeof item.id !== "string" || typeof item.reason !== "string" || item.reason.trim() === "") {
      throw new Error(`${file}: keep_png 每项都要有 id 和写明原因的 reason`);
    }
    keepPng.push({ id: item.id, reason: item.reason });
  }
  const spriteAtlas = parseSpriteAtlas(doc.sprite_atlas, profiles, file);
  const cellTints = parseCellTints(doc.cell_tints, file);
  const atlasDisplayScalePrefixes = parseDisplayScale(doc.sprite_atlas_display_scale, file);
  const base = { profiles, byAssetType, keepPng, cellTints, atlasDisplayScalePrefixes };
  return spriteAtlas ? { ...base, spriteAtlas } : base;
}

/** `sprite_atlas: <profile>`: optional; when given it must name a lossless profile (frames must not blur). */
function parseDisplayScale(raw: unknown, file: string): string[] {
  if (raw === undefined) return [];
  const prefixes = typeof raw === "object" && raw !== null ? (raw as Record<string, unknown>).id_prefixes : undefined;
  if (!Array.isArray(prefixes) || !prefixes.every((p) => typeof p === "string" && p.length > 0)) throw new Error(`${file}: sprite_atlas_display_scale.id_prefixes 必须是非空字符串列表`);
  return prefixes as string[];
}

/** 这张图集打包时要不要缩到显示尺寸。 */
export function scalesToDisplay(config: PipelineConfig, id: string): boolean {
  return config.atlasDisplayScalePrefixes.some((p) => id.startsWith(p));
}

function parseSpriteAtlas(name: unknown, profiles: Readonly<Record<string, Profile>>, file: string): Profile | undefined {
  if (name === undefined) return undefined;
  const profile = typeof name === "string" ? profiles[name] : undefined;
  if (!profile) throw new Error(`${file}: sprite_atlas 引用了不存在的 profile ${String(name)}`);
  if (profile.mode !== "lossless") throw new Error(`${file}: sprite_atlas 的 profile ${String(name)} 必须是 lossless（序列帧图集无损）`);
  return profile;
}

export function loadPipeline(file: string): PipelineConfig {
  if (!existsSync(file)) throw new Error(`没有素材管线配置：${file}`);
  return parsePipeline(readFileSync(file, "utf8"), file);
}

/** The profile for an asset type; a type the config does not name is a config error. */
export function profileFor(config: PipelineConfig, assetType: keyof typeof CATEGORY_SPECS): Profile {
  const name = config.byAssetType[assetType];
  const profile = name === undefined ? undefined : config.profiles[name];
  if (!profile) throw new Error(`素材管线配置没有给资源类型 ${assetType} 指定 profile`);
  return profile;
}

const PNG_SIGNATURE = Buffer.from([0x89, 0x50, 0x4e, 0x47, 0x0d, 0x0a, 0x1a, 0x0a]);

export function pngSize(png: Buffer): { width: number; height: number } {
  if (png.length < 24 || !png.subarray(0, 8).equals(PNG_SIGNATURE) || png.toString("latin1", 12, 16) !== "IHDR") {
    throw new Error("不是 PNG 文件（素材管线只接受 PNG 原图）");
  }
  return { width: png.readUInt32BE(16), height: png.readUInt32BE(20) };
}

/** Size and alpha flag of a WebP file, read from its header. */
export function webpInfo(data: Buffer): { width: number; height: number; hasAlpha: boolean } {
  if (data.length < 30 || data.toString("latin1", 0, 4) !== "RIFF" || data.toString("latin1", 8, 12) !== "WEBP") throw new Error("不是 WebP 文件");
  const kind = data.toString("latin1", 12, 16);
  if (kind === "VP8X") {
    return { width: 1 + data.readUIntLE(24, 3), height: 1 + data.readUIntLE(27, 3), hasAlpha: (data[20]! & 0x10) !== 0 };
  }
  if (kind === "VP8L") {
    const bits = data.readUInt32LE(21);
    return { width: 1 + (bits & 0x3fff), height: 1 + ((bits >>> 14) & 0x3fff), hasAlpha: ((bits >>> 28) & 1) === 1 };
  }
  if (kind === "VP8 ") return { width: data.readUInt16LE(26) & 0x3fff, height: data.readUInt16LE(28) & 0x3fff, hasAlpha: false };
  throw new Error(`不认识的 WebP 块：${kind}`);
}

const FALLBACK_PATHS = ["/opt/homebrew/bin/cwebp", "/usr/local/bin/cwebp"];

/** Path of cwebp: the explicit path, else SHJ_CWEBP, else PATH, else the usual Homebrew spots. */
export function resolveCwebp(explicit?: string): string {
  const named = explicit ?? process.env.SHJ_CWEBP;
  if (named) {
    if (!existsSync(named)) throw new Error(`找不到 cwebp：${named}（make assets 需要 libwebp 的 cwebp，未做任何转换）`);
    return named;
  }
  const dirs = (process.env.PATH ?? "").split(delimiter).filter((d) => d !== "");
  for (const candidate of [...dirs.map((d) => join(d, "cwebp")), ...FALLBACK_PATHS]) {
    if (existsSync(candidate)) return candidate;
  }
  throw new Error("找不到 cwebp：make assets 需要 libwebp 的 cwebp（macOS：brew install webp），也可用环境变量 SHJ_CWEBP 指定路径；不会回退到 PNG");
}

/** Scaled size that fits maxEdge, aspect ratio kept, never enlarged. */
export function fitEdge(width: number, height: number, maxEdge: number): { width: number; height: number } {
  const longEdge = Math.max(width, height);
  if (longEdge <= maxEdge) return { width, height };
  const scale = maxEdge / longEdge;
  return { width: Math.max(1, Math.round(width * scale)), height: Math.max(1, Math.round(height * scale)) };
}

export function toWebp(png: Buffer, profile: Profile, cwebpPath?: string): WebpImage {
  const cwebp = resolveCwebp(cwebpPath);
  const source = pngSize(png);
  const target = fitEdge(source.width, source.height, profile.maxEdge);
  const dir = mkdtempSync(join(tmpdir(), "shj-cwebp-"));
  try {
    const input = join(dir, "in.png");
    const output = join(dir, "out.webp");
    writeFileSync(input, png);
    const args = ["-quiet", "-m", String(profile.method), "-q", String(profile.quality)];
    if (profile.mode === "lossless") args.push("-lossless");
    else args.push("-alpha_q", String(profile.alphaQuality));
    if (target.width !== source.width || target.height !== source.height) args.push("-resize", String(target.width), String(target.height));
    args.push(input, "-o", output);
    try {
      execFileSync(cwebp, args, { stdio: ["ignore", "pipe", "pipe"] });
    } catch (error) {
      const stderr = (error as { stderr?: Buffer }).stderr?.toString("utf8").trim() ?? "";
      throw new Error(`cwebp 转换失败（${cwebp}）：${stderr || (error instanceof Error ? error.message : String(error))}`);
    }
    const data = readFileSync(output);
    return { data, ...webpInfo(data) };
  } finally {
    rmSync(dir, { recursive: true, force: true });
  }
}
