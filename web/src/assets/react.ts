import { createContext, createElement, useCallback, useContext, useSyncExternalStore, type ReactElement, type ReactNode } from "react";
import type { AssetLoader, AssetResult } from "./loader";
import type { ResourceId } from "./manifest";
import { getImageLoader } from "./runtime";

const LoaderContext = createContext<AssetLoader<HTMLImageElement> | null>(null);

interface AssetProviderProps {
  readonly loader: AssetLoader<HTMLImageElement>;
  readonly children: ReactNode;
}

/** 测试与样张里注入加载器；不注入时用浏览器单例。 */
export function AssetProvider({ loader, children }: AssetProviderProps): ReactElement {
  return createElement(LoaderContext.Provider, { value: loader }, children);
}

export function useImageAsset(id: ResourceId): AssetResult<HTMLImageElement> {
  const loader = useContext(LoaderContext) ?? getImageLoader();
  const subscribe = useCallback(
    (onChange: () => void) => loader.subscribe((changed) => changed === id && onChange()),
    [loader, id],
  );
  const read = useCallback(() => loader.peek(id), [loader, id]);
  return useSyncExternalStore(subscribe, read);
}
