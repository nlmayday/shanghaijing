// 浏览器里的资源加载器单例：图标等图片按 ID 取，资源包在 packs/（make assets 生成，不进 git）。
import { createAssetLoader, type AssetIssue, type AssetLoader } from "./loader";
import { parseManifest } from "./manifest";

export const PACK_BASE = "packs/";
export const MANIFEST_FILE = "manifest.json";
export const LICENSES_FILE = "licenses.json";

const staleListeners = new Set<() => void>();
let stale = false;

/** 资源包比客户端构建新或旧：界面提示刷新。 */
export function onAssetsStale(listener: () => void): () => void {
  staleListeners.add(listener);
  if (stale) listener();
  return () => staleListeners.delete(listener);
}

function report(issue: AssetIssue): void {
  console.warn(`[assets] ${issue.kind}`, issue);
}

function loadImage(url: string): Promise<HTMLImageElement> {
  return new Promise((resolve, reject) => {
    const img = new Image();
    img.decoding = "async";
    img.onload = () => resolve(img);
    img.onerror = () => reject(new Error(`image failed: ${url}`));
    img.src = url;
  });
}

let imageLoader: AssetLoader<HTMLImageElement> | null = null;

export function getImageLoader(): AssetLoader<HTMLImageElement> {
  imageLoader ??= createAssetLoader<HTMLImageElement>({
    baseUrl: PACK_BASE,
    loadManifest: async () => {
      const res = await fetch(`${PACK_BASE}${MANIFEST_FILE}`, { cache: "no-cache" });
      if (!res.ok) throw new Error(`manifest http ${res.status}`);
      return parseManifest(await res.json());
    },
    fetchResource: loadImage,
    expectedBuild: __SHJ_ASSET_BUILD__,
    report,
    onStale: () => {
      stale = true;
      staleListeners.forEach((fn) => fn());
    },
  });
  return imageLoader;
}
