import "../../i18n/gallery-copy";
import { useState, type ReactElement, type ReactNode } from "react";
import { t } from "../../i18n";
import { ConnectionIndicator, Icon } from "../../ui";
import {
  CONNECTION_SAMPLES,
  GALLERY_CONTROLS,
  ICON_SAMPLES,
  stateLabel,
} from "./gallery-samples";
import "./gallery.css";

export { GALLERY_CONTROLS } from "./gallery-samples";

/** PC 优先（2026-12-01）：1280×720 与 1920×1080；844×390 手机视口留到 P9。 */
type Viewport = "pc" | "pc-1080";

const VIEWPORTS: readonly { readonly id: Viewport; readonly label: string }[] =
  [
    { id: "pc", label: "1280×720" },
    { id: "pc-1080", label: "1920×1080" },
  ];

/**
 * 样张页外壳：标题栏、视口切换与视口框。框内用 data-viewport 重新计算全部 tokens 尺寸，所以框里看到的就是该视口下的真实大小。
 * 单独拆出来，视口切换的测试不必渲染整页样张。
 */
export function GalleryShell({
  children,
}: {
  readonly children: ReactNode;
}): ReactElement {
  const [viewport, setViewport] = useState<Viewport>("pc");
  return (
    <main className="gallery">
      <header className="gallery__bar">
        <h1 className="gallery__title">{t("loc.ui.gallery.title")}</h1>
        <span>{t("loc.ui.gallery.viewport")}</span>
        {VIEWPORTS.map((v) => (
          <button
            key={v.id}
            type="button"
            className="gallery__vp"
            aria-pressed={viewport === v.id}
            onClick={() => setViewport(v.id)}
          >
            {v.label}
          </button>
        ))}
        <a href="#/">{t("loc.ui.app.back_home")}</a>
      </header>
      <div className="gallery__frame" data-viewport={viewport}>
        {children}
      </div>
    </main>
  );
}

// 控件样张页（只在开发构建里有路由）：按控件列出五种状态。
export default function Gallery(): ReactElement {
  return (
    <GalleryShell>
      {GALLERY_CONTROLS.map((control) => (
        <section
          key={control.id}
          className="gallery__control"
          data-control={control.id}
        >
          <h2 className="gallery__control-title">{control.title}</h2>
          <div className="gallery__states">
            {control.states.map((state) => (
              <div
                key={state}
                className="gallery__cell"
                data-sample-state={state}
              >
                <span className="gallery__state-label">
                  {stateLabel(state)}
                </span>
                {control.render(state)}
              </div>
            ))}
          </div>
        </section>
      ))}
      <section className="gallery__control" data-sample="icons">
        <h2 className="gallery__control-title">{t("loc.ui.gallery.icons")}</h2>
        <div className="gallery__states">
          {ICON_SAMPLES.map(({ group, ids }) => (
            <div key={group} className="gallery__cell" data-icon-group={group}>
              <span className="gallery__state-label">
                {t(`loc.ui.gallery.icons.${group}`)}
              </span>
              <span className="gallery-row">
                {ids.map((id) => (
                  <span key={id} className="gallery__icon">
                    <Icon id={id} label={id} />
                  </span>
                ))}
              </span>
            </div>
          ))}
        </div>
      </section>
      <section className="gallery__control" data-sample="connection">
        <h2 className="gallery__control-title">
          {t("loc.ui.gallery.connection")}
        </h2>
        <div className="gallery__states">
          {CONNECTION_SAMPLES.map((state) => (
            <div key={state.status} className="gallery__cell">
              <ConnectionIndicator state={state} onRetry={() => undefined} />
            </div>
          ))}
        </div>
      </section>
    </GalleryShell>
  );
}
