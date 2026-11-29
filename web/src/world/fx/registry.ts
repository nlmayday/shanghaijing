import type { FxLoader, FxModule, FxRegistry } from "./types";

/** Called when a registered module fails to load; the fallback is used. */
export type FxLoadErrorReporter = (key: string, error: unknown) => void;

/**
 * Builds a registry over `loaders` (key to lazy import). Unknown keys and
 * failed loads resolve to `fallback`; each key is loaded at most once.
 */
export function createFxRegistry<Stage>(
  loaders: Readonly<Record<string, FxLoader<Stage>>>,
  fallback: FxModule<Stage>,
  onLoadError: FxLoadErrorReporter = () => undefined,
): FxRegistry<Stage> {
  const cache = new Map<string, Promise<FxModule<Stage>>>();
  const load = (key: string): Promise<FxModule<Stage>> => {
    if (!Object.hasOwn(loaders, key)) return Promise.resolve(fallback);
    const loader = loaders[key];
    if (loader === undefined) return Promise.resolve(fallback);
    return loader().catch((error: unknown) => {
      onLoadError(key, error);
      return fallback;
    });
  };
  return {
    resolve(key: string): Promise<FxModule<Stage>> {
      const hit = cache.get(key);
      if (hit !== undefined) return hit;
      const pending = load(key);
      cache.set(key, pending);
      return pending;
    },
  };
}
