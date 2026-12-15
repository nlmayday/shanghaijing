import type { ReactElement } from "react";
import { t } from "../i18n";

interface HomeProps {
  readonly devPages: boolean;
}

// 首屏空壳。P1 换成登录与选角。
export function Home({ devPages }: HomeProps): ReactElement {
  return (
    <main className="home">
      <h1 className="home__title">{t("loc.ui.app.title")}</h1>
      <nav className="home__nav">
        <a href="#/world?mock=1">{t("loc.ui.home.enter_world")}</a>
        <a href="#/panel/demo">{t("loc.ui.home.open_panel")}</a>
        <a href="#/panel/credits">{t("loc.ui.home.open_credits")}</a>
        {devPages ? <a href="#/dev/gallery">{t("loc.ui.home.open_gallery")}</a> : null}
      </nav>
    </main>
  );
}
