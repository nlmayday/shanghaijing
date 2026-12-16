// 浏览器里的资源加载器单例：图标等图片按 ID 取。资源包由 make assets 生成（不进 git），
// 根地址默认同域 packs/，部署时可改成对象存储（pack-config.ts）；配置了皮肤时清单按皮肤覆盖（skin.ts）。
import { createAssetLoader, type AssetIssue, type AssetLoader } from "./loader";
import type { Manifest } from "./manifest";
import { packConfig } from "./pack-config";
import { loadPackManifest, MANIFEST_FILE } from "./skin";

export { MANIFEST_FILE };
export const LICENSES_FILE = "licenses.json";

/** 资源包根地址（以 / 结尾）。 */
export const packBase = (): string => packConfig().base;

let manifest: Promise<Manifest> | null = null;

/** 清单（基础清单加皮肤覆盖），各加载器共用一次读取；失败后下次再取会重试。 */
export function sharedManifest(): Promise<Manifest> {
  manifest ??= loadPackManifest(
    packConfig(),
    async (url) => {
      const res = await fetch(url, { cache: "no-cache" });
      if (!res.ok) throw new Error(`manifest http ${res.status}`);
      return res.json() as Promise<unknown>;
    },
    (detail) => console.warn("[assets] skin manifest ignored", detail),
  ).catch((err: unknown) => {
    manifest = null;
    throw err;
  });
  return manifest;
}

/** 图片从对象存储跨域加载时要当 WebGL 纹理或画到画布上，统一用匿名跨域。 */
export function loadImage(url: string): Promise<HTMLImageElement> {
  return new Promise((resolve, reject) => {
    const img = new Image();
    img.crossOrigin = "anonymous";
    img.decoding = "async";
    img.onload = () => resolve(img);
    img.onerror = () => reject(new Error(`image failed: ${url}`));
    img.src = url;
  });
}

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

let imageLoader: AssetLoader<HTMLImageElement> | null = null;

export function getImageLoader(): AssetLoader<HTMLImageElement> {
  imageLoader ??= createAssetLoader<HTMLImageElement>({
    baseUrl: packBase(),
    loadManifest: sharedManifest,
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
