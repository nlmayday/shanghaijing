// 按资源 ID 加载精灵交给 PixiJS：Flare 占位精灵（帧表 JSON + 图集），或序列帧图集（帧表按 docs/architecture/assets.md §4）。
// 缺失或失败由资源层降级为占位。
import { Assets, Rectangle, Texture } from "pixi.js";
import { createAssetLoader, type AssetIssue, type AssetLoader } from "../../assets/loader";
import { packBase, sharedManifest } from "../../assets/runtime";
import type { ManifestEntry } from "../../assets/manifest";
import { bodyBoxes, frameKey, type BodyBox } from "./atlas-body";
import { atlasToSpriteFile, isAtlasTable, parseAtlasTable, type AtlasPlayOptions, type AtlasTable } from "./atlas-sprite";
import { parseSpriteFile, type FrameRect, type SpriteFile } from "./flare-sprite";

/** 用到的动作：站立、跑动，以及 P1 v0.1 起的挥砍、施法、受击、死亡（含回退用的格挡、重击死亡）。只加载它们用到的图集。 */
export const USED_ACTIONS = ["stance", "run", "swing", "cast", "hit", "die", "block", "critdie"] as const;

export interface LoadedSprite {
  readonly file: SpriteFile;
  /** 与 file.images 同序；没用到的图集为 null。 */
  readonly sheets: readonly (Texture | null)[];
  frameTexture(image: number, rect: FrameRect): Texture | null;
  /** 序列帧图集某帧的实际身体框（不透明像素包围框，遮挡判断用）；没有这个函数或读不到像素时按整格。 */
  readonly bodyBox?: (rect: FrameRect) => BodyBox | null;
  /** 固定显示倍率（序列帧图集帧表的 scale）；不给时按 unitFit 或 Flare 占位倍率。 */
  readonly scale?: number;
}

function splitUrl(url: string): { dir: string; query: string } {
  const [path = "", query = ""] = url.split("?");
  return { dir: path.slice(0, path.lastIndexOf("/") + 1), query: query ? `?${query}` : "" };
}

/** 按格子切图集，同一格只切一次。 */
function frameSlicer(sheets: readonly (Texture | null)[]): LoadedSprite["frameTexture"] {
  const cache = new Map<string, Texture>();
  return (image, rect) => {
    const sheet = sheets[image];
    if (!sheet) return null;
    const key = `${image}:${rect[0]}:${rect[1]}:${rect[2]}:${rect[3]}`;
    let tex = cache.get(key);
    if (!tex) {
      tex = new Texture({ source: sheet.source, frame: new Rectangle(rect[0], rect[1], rect[2], rect[3]) });
      cache.set(key, tex);
    }
    return tex;
  };
}

async function fetchJson(url: string): Promise<unknown> {
  const res = await fetch(url);
  if (!res.ok) throw new Error(`sprite http ${res.status}`);
  return res.json() as Promise<unknown>;
}

/** 序列帧图集（docs/architecture/assets.md §4）：帧表给格子、锚点、比例与动作列；图片地址由调用方给。 */
async function atlasSprite(raw: unknown, imageUrl: (table: AtlasTable) => string, opts: AtlasPlayOptions): Promise<LoadedSprite> {
  const table = parseAtlasTable(raw);
  const { file, scale } = atlasToSpriteFile(table, opts);
  const sheet = await Assets.load<Texture>(imageUrl(table));
  const sheets = [sheet];
  const boxes = measureBodies(sheet, file);
  return { file, sheets, scale, frameTexture: frameSlicer(sheets), ...(boxes === null ? {} : { bodyBox: (rect: FrameRect) => boxes.get(frameKey(rect)) ?? null }) };
}

/** 读图集像素，算出各帧的身体框；画布不可用或跨域读不到像素时返回 null（遮挡退回按整格）。 */
function measureBodies(sheet: Texture, file: SpriteFile): Map<string, BodyBox | null> | null {
  const source = sheet.source.resource as CanvasImageSource | null | undefined;
  const { pixelWidth: w, pixelHeight: h } = sheet.source;
  if (source == null || typeof document === "undefined" || w <= 0 || h <= 0) return null;
  try {
    const canvas = Object.assign(document.createElement("canvas"), { width: w, height: h });
    const ctx = canvas.getContext("2d", { willReadFrequently: true });
    if (ctx === null) return null;
    ctx.drawImage(source, 0, 0);
    const rects = Object.values(file.actions).flatMap((a) => a.frames.flat());
    return bodyBoxes(ctx.getImageData(0, 0, w, h).data, w, rects);
  } catch (err: unknown) {
    console.warn("[sprites] body measure failed", err);
    return null;
  }
}

/** 图片与帧表同目录时，按帧表的 image 取图（开发预览的工作稿）。 */
const beside = (tableUrl: string) => (table: AtlasTable): string => {
  const { dir, query } = splitUrl(tableUrl);
  return `${dir}${table.image}${query}`;
};

/** 按地址加载一张序列帧图集的帧表与图（开发预览走这里）。 */
export async function loadAtlasSprite(url: string, opts: AtlasPlayOptions = {}): Promise<LoadedSprite> {
  return atlasSprite(await fetchJson(url), beside(url), opts);
}

/**
 * 清单条目 → 精灵。序列帧图集（P2-D16：条目带 frames）读 frames 指的帧表，图用条目的 file（带内容哈希）；
 * 否则 file 是 json：帧表形状的按图集读（图在同目录），其余按 Flare 帧表读。
 */
async function loadSprite(url: string, entry: ManifestEntry, resolve: (file: string) => string): Promise<LoadedSprite> {
  if (entry.frames !== undefined) return atlasSprite(await fetchJson(resolve(entry.frames)), () => url, {});
  const raw = await fetchJson(url);
  if (isAtlasTable(raw)) return atlasSprite(raw, beside(url), {});
  const file = parseSpriteFile(raw);
  const { dir, query } = splitUrl(url);
  const used = new Set(USED_ACTIONS.map((a) => file.actions[a]?.image).filter((i): i is number => i !== undefined));
  const sheets = await Promise.all(
    file.images.map((img, i) => (used.has(i) ? Assets.load<Texture>(`${dir}${img}${query}`) : Promise.resolve(null))),
  );
  return { file, sheets, frameTexture: frameSlicer(sheets) };
}

function report(issue: AssetIssue): void {
  console.warn(`[sprites] ${issue.kind}`, issue);
}

let loader: AssetLoader<LoadedSprite> | null = null;

export function getSpriteLoader(): AssetLoader<LoadedSprite> {
  loader ??= createAssetLoader<LoadedSprite>({
    baseUrl: packBase(),
    loadManifest: sharedManifest,
    fetchResource: loadSprite,
    expectedBuild: __SHJ_ASSET_BUILD__,
    report,
  });
  return loader;
}
