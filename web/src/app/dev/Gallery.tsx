import type { ReactElement } from "react";
import { t } from "../../i18n";

// 控件样张页（只在开发构建里有路由）。P0-C05 填内容。
export default function Gallery(): ReactElement {
  return (
    <main className="app-message">
      <h2>{t("loc.ui.home.open_gallery")}</h2>
      <a href="#/">{t("loc.ui.app.back_home")}</a>
    </main>
  );
}
