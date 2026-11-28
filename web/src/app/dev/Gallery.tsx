import { useState, type ReactElement } from "react";
import { t } from "../../i18n";
import { GALLERY_CONTROLS, stateLabel } from "./gallery-samples";
import "./gallery.css";

export { GALLERY_CONTROLS } from "./gallery-samples";

type Viewport = "mobile" | "pc";

// 控件样张页（只在开发构建里有路由）：按控件列出五种状态，可切换 844×390 与 1280×720 两种视口。
// 框内用 data-viewport 重新计算全部 tokens 尺寸，所以框里看到的就是该视口下的真实大小。
export default function Gallery(): ReactElement {
  const [viewport, setViewport] = useState<Viewport>("mobile");
  return (
    <main className="gallery">
      <header className="gallery__bar">
        <h1 className="gallery__title">{t("loc.ui.gallery.title")}</h1>
        <span>{t("loc.ui.gallery.viewport")}</span>
        <button type="button" className="gallery__vp" aria-pressed={viewport === "mobile"} onClick={() => setViewport("mobile")}>
          844×390
        </button>
        <button type="button" className="gallery__vp" aria-pressed={viewport === "pc"} onClick={() => setViewport("pc")}>
          1280×720
        </button>
        <a href="#/">{t("loc.ui.app.back_home")}</a>
      </header>
      <div className="gallery__frame" data-viewport={viewport}>
        {GALLERY_CONTROLS.map((control) => (
          <section key={control.id} className="gallery__control" data-control={control.id}>
            <h2 className="gallery__control-title">{control.title}</h2>
            <div className="gallery__states">
              {control.states.map((state) => (
                <div key={state} className="gallery__cell" data-sample-state={state}>
                  <span className="gallery__state-label">{stateLabel(state)}</span>
                  {control.render(state)}
                </div>
              ))}
            </div>
          </section>
        ))}
      </div>
    </main>
  );
}
