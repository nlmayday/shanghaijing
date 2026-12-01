import { lazy, Suspense, useEffect, useState, useSyncExternalStore, type ReactElement } from "react";
import { onAssetsStale } from "../assets/runtime";
import { t } from "../i18n";
import { Toast } from "../ui/Toast";
import { AccountEntry } from "./account/AccountEntry";
import { resolveRoute, type DevPageId, type PanelId, type Route } from "./routes";

// 世界模块与每个系统面板各自懒加载成独立分包；开发页只在开发构建里打包。
const WorldPage = lazy(() => import("../world/WorldPage"));

const panels: Record<PanelId, ReturnType<typeof lazy>> = {
  demo: lazy(() => import("./panels/demo/DemoPanel")),
  credits: lazy(() => import("./panels/credits/CreditsPanel")),
};

const devPages: Record<DevPageId, ReturnType<typeof lazy>> | null = __SHJ_DEV_PAGES__
  ? { gallery: lazy(() => import("./dev/Gallery")), fx: lazy(() => import("./dev/FxPlayground")), screens: lazy(() => import("./dev/ScreenPreview")) }
  : null;

function subscribe(onChange: () => void): () => void {
  window.addEventListener("hashchange", onChange);
  return () => window.removeEventListener("hashchange", onChange);
}

const readHash = (): string => window.location.hash;

function NotFound(): ReactElement {
  return (
    <main className="app-message">
      <p>{t("loc.ui.app.not_found")}</p>
      <a href="#/">{t("loc.ui.app.back_home")}</a>
    </main>
  );
}

function renderRoute(route: Route): ReactElement {
  switch (route.kind) {
    case "home":
      return <AccountEntry />;
    case "world":
      return <WorldPage />;
    case "panel": {
      const Panel = panels[route.panelId];
      return <Panel />;
    }
    case "dev": {
      const Page = devPages?.[route.pageId];
      return Page ? <Page /> : <NotFound />;
    }
    case "not-found":
      return <NotFound />;
  }
}

// 资源包与客户端构建不一致时提示刷新（P0-C06）。
function AssetStaleNotice(): ReactElement | null {
  const [stale, setStale] = useState(false);
  useEffect(() => onAssetsStale(() => setStale(true)), []);
  if (!stale) return null;
  return (
    <div className="app-notice">
      <Toast
        kind="warn"
        text={t("loc.ui.assets.stale")}
        action={{ label: t("loc.ui.assets.refresh"), onPress: () => window.location.reload() }}
      />
    </div>
  );
}

export function App(): ReactElement {
  const hash = useSyncExternalStore(subscribe, readHash);
  const route = resolveRoute(hash, devPages !== null);
  return (
    <>
      <Suspense fallback={<div className="app-message">{t("loc.ui.app.loading")}</div>}>{renderRoute(route)}</Suspense>
      <AssetStaleNotice />
    </>
  );
}
