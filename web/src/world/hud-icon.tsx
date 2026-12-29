// HUD 位图图标的世界侧实现（P1-C09）：HUD 分包不直接引用资源加载器，由世界页注入这个渲染函数。
// 原因是预算：通用 Icon 与资源加载器被首屏的模块图引用，HUD 一用就会把加载器代码带进首屏。
import { createElement, useCallback, useSyncExternalStore, type ReactElement, type ReactNode } from "react";
import { createAssetLoader, type AssetIssue, type AssetLoader } from "../assets/loader";
import type { ResourceId } from "../assets/manifest";
import type { HudIconRenderer } from "../app/panels/hud/hud-types";
import { loadImage, packBase, sharedManifest } from "../assets/runtime";
import "../ui/shared.css";
import "../ui/icon.css";

interface HudIconViewProps {
  readonly id: ResourceId;
  readonly label: string;
  readonly loader: AssetLoader<HTMLImageElement>;
  /** 图没到时画的内容（状态字形等）；不给时画资源 ID 的域前缀。 */
  readonly fallback?: ReactNode;
}

// 与 ui/Icon 同样的呈现：加载中、清单里没有、加载失败都显示同一种占位，不留空白。
function HudIconView({ id, label, loader, fallback }: HudIconViewProps): ReactElement {
  const subscribe = useCallback((onChange: () => void) => loader.subscribe((changed) => changed === id && onChange()), [loader, id]);
  const asset = useSyncExternalStore(subscribe, () => loader.peek(id));
  if (asset.status === "ready") {
    return (
      <span className="ui-icon" data-asset-state="ready" data-placeholder={asset.placeholder} role="img" aria-label={label}>
        <img className="ui-icon__img" src={asset.value.src} alt="" draggable={false} />
      </span>
    );
  }
  return (
    <span className="ui-icon ui-icon--fallback" data-asset-state={asset.status} role="img" aria-label={label}>
      {fallback ?? id.split("_")[0]}
    </span>
  );
}

export function createIconRenderer(getLoader: () => AssetLoader<HTMLImageElement>): HudIconRenderer {
  return (id, label, fallback) => createElement(HudIconView, { id, label, loader: getLoader(), fallback });
}

function report(issue: AssetIssue): void {
  console.warn(`[hud-icons] ${issue.kind}`, issue);
}

let shared: AssetLoader<HTMLImageElement> | null = null;

function sharedLoader(): AssetLoader<HTMLImageElement> {
  shared ??= createAssetLoader<HTMLImageElement>({
    baseUrl: packBase(),
    loadManifest: sharedManifest,
    fetchResource: loadImage,
    expectedBuild: __SHJ_ASSET_BUILD__,
    report,
  });
  return shared;
}

export const renderHudIcon: HudIconRenderer = createIconRenderer(sharedLoader);
