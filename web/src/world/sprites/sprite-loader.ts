// 按资源 ID 加载 Flare 占位精灵（帧表 JSON + 图集），交给 PixiJS。缺失或失败由资源层降级为占位。
import { Assets, Rectangle, Texture } from "pixi.js";
import { createAssetLoader, type AssetIssue, type AssetLoader } from "../../assets/loader";
import { parseManifest } from "../../assets/manifest";
import { MANIFEST_FILE, PACK_BASE } from "../../assets/runtime";
import { parseSpriteFile, type FrameRect, type SpriteFile } from "./flare-sprite";

/** 用到的动作：站立、跑动，以及 P1 v0.1 起的挥砍、施法、受击、死亡（含回退用的格挡、重击死亡）。只加载它们用到的图集。 */
export const USED_ACTIONS = ["stance", "run", "swing", "cast", "hit", "die", "block", "critdie"] as const;

export interface LoadedSprite {
  readonly file: SpriteFile;
  /** 与 file.images 同序；没用到的图集为 null。 */
  readonly sheets: readonly (Texture | null)[];
  frameTexture(image: number, rect: FrameRect): Texture | null;
  /** 固定显示倍率（开发预览图集用）；不给时按 unitFit 或 Flare 占位倍率。 */
  readonly scale?: number;
}

function splitUrl(url: string): { dir: string; query: string } {
  const [path = "", query = ""] = url.split("?");
  return { dir: path.slice(0, path.lastIndexOf("/") + 1), query: query ? `?${query}` : "" };
}

async function loadSprite(url: string): Promise<LoadedSprite> {
  const res = await fetch(url);
  if (!res.ok) throw new Error(`sprite http ${res.status}`);
  const file = parseSpriteFile(await res.json());
  const { dir, query } = splitUrl(url);
  const used = new Set(USED_ACTIONS.map((a) => file.actions[a]?.image).filter((i): i is number => i !== undefined));
  const sheets = await Promise.all(
    file.images.map((img, i) => (used.has(i) ? Assets.load<Texture>(`${dir}${img}${query}`) : Promise.resolve(null))),
  );
  const cache = new Map<string, Texture>();
  return {
    file,
    sheets,
    frameTexture(image, rect) {
      const sheet = sheets[image];
      if (!sheet) return null;
      const key = `${image}:${rect[0]}:${rect[1]}:${rect[2]}:${rect[3]}`;
      let tex = cache.get(key);
      if (!tex) {
        tex = new Texture({ source: sheet.source, frame: new Rectangle(rect[0], rect[1], rect[2], rect[3]) });
        cache.set(key, tex);
      }
      return tex;
    },
  };
}

function report(issue: AssetIssue): void {
  console.warn(`[sprites] ${issue.kind}`, issue);
}

let loader: AssetLoader<LoadedSprite> | null = null;

export function getSpriteLoader(): AssetLoader<LoadedSprite> {
  loader ??= createAssetLoader<LoadedSprite>({
    baseUrl: PACK_BASE,
    loadManifest: async () => {
      const res = await fetch(`${PACK_BASE}${MANIFEST_FILE}`, { cache: "no-cache" });
      if (!res.ok) throw new Error(`manifest http ${res.status}`);
      return parseManifest(await res.json());
    },
    fetchResource: loadSprite,
    expectedBuild: __SHJ_ASSET_BUILD__,
    report,
  });
  return loader;
}
