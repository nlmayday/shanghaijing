// 资源层：按资源 ID 加载，带缓存、合并并发请求、失败降级（05_technology/01 §7；docs/tasks/README.md §8）。
// 从不抛异常：缺 ID、加载失败、清单读不到都返回可显示占位的结果并上报，渲染循环不会因此中断。
import type { Manifest, ManifestEntry, ResourceId } from "./manifest";

export type AssetResult<T> =
  | { readonly status: "loading" }
  | { readonly status: "ready"; readonly value: T; readonly placeholder: boolean; readonly entry: ManifestEntry }
  | { readonly status: "missing" }
  | { readonly status: "failed" };

export type AssetIssue =
  | { readonly kind: "missing-id"; readonly id: string }
  | { readonly kind: "load-failed"; readonly id: string; readonly detail: string }
  | { readonly kind: "manifest-failed"; readonly detail: string }
  | { readonly kind: "stale-manifest"; readonly expected: string; readonly actual: string };

export interface AssetLoaderDeps<T> {
  /** 资源包根地址，例如 "packs/"。 */
  readonly baseUrl: string;
  readonly loadManifest: () => Promise<Manifest>;
  /** url 是条目 file 的完整地址；resolve 把条目里别的相对路径（如图集帧表 frames）换成同样带根地址与版本参数的地址。 */
  readonly fetchResource: (url: string, entry: ManifestEntry, resolve: (file: string) => string) => Promise<T>;
  /** 客户端构建时记下的资源包标识；null 表示不检查。 */
  readonly expectedBuild: string | null;
  readonly report: (issue: AssetIssue) => void;
  readonly onStale?: (info: { expected: string; actual: string }) => void;
}

export interface AssetLoader<T> {
  get(id: ResourceId): Promise<AssetResult<T>>;
  /** 同步取当前结果；没加载过的会开始加载并返回 loading。 */
  peek(id: ResourceId): AssetResult<T>;
  /** 某个资源结果变化时通知（界面据此重绘）。 */
  subscribe(listener: (id: ResourceId) => void): () => void;
}

const LOADING = { status: "loading" } as const;
const MISSING = { status: "missing" } as const;
const FAILED = { status: "failed" } as const;

export function createAssetLoader<T>(deps: AssetLoaderDeps<T>): AssetLoader<T> {
  let manifest: Promise<Manifest | null> | null = null;
  const inflight = new Map<ResourceId, Promise<AssetResult<T>>>();
  const settled = new Map<ResourceId, AssetResult<T>>();
  const listeners = new Set<(id: ResourceId) => void>();

  const readManifest = (): Promise<Manifest | null> => {
    manifest ??= deps.loadManifest().then(
      (m) => {
        if (deps.expectedBuild !== null && m.build !== null && m.build !== deps.expectedBuild) {
          const info = { expected: deps.expectedBuild, actual: m.build };
          deps.report({ kind: "stale-manifest", ...info });
          deps.onStale?.(info);
        }
        return m;
      },
      (err: unknown) => {
        deps.report({ kind: "manifest-failed", detail: String(err) });
        return null;
      },
    );
    return manifest;
  };

  // 资源地址带上清单的构建标识：清单换了，浏览器缓存里的旧图不会被拿来用。
  const urlOf = (m: Manifest, file: string): string => {
    const version = m.build ?? deps.expectedBuild;
    return `${deps.baseUrl}${file}${version ? `?v=${encodeURIComponent(version)}` : ""}`;
  };

  const load = async (id: ResourceId): Promise<AssetResult<T>> => {
    const m = await readManifest();
    if (!m) return FAILED;
    const entry = m.entries.get(id);
    if (!entry) {
      deps.report({ kind: "missing-id", id });
      return MISSING;
    }
    try {
      const value = await deps.fetchResource(urlOf(m, entry.file), entry, (file) => urlOf(m, file));
      return { status: "ready", value, placeholder: entry.placeholder, entry };
    } catch (err: unknown) {
      deps.report({ kind: "load-failed", id, detail: String(err) });
      return FAILED;
    }
  };

  const get = (id: ResourceId): Promise<AssetResult<T>> => {
    const done = settled.get(id);
    if (done) return Promise.resolve(done);
    let p = inflight.get(id);
    if (!p) {
      p = load(id).then((result) => {
        settled.set(id, result);
        inflight.delete(id);
        listeners.forEach((fn) => fn(id));
        return result;
      });
      inflight.set(id, p);
    }
    return p;
  };

  return {
    get,
    peek(id) {
      const done = settled.get(id);
      if (done) return done;
      void get(id);
      return LOADING;
    },
    subscribe(listener) {
      listeners.add(listener);
      return () => listeners.delete(listener);
    },
  };
}
