import type { ReactElement } from "react";
import { t } from "../i18n";

// 世界模块入口（懒加载）。P0-C09 起在这里挂 PixiJS 场景。
export default function WorldPage(): ReactElement {
  return (
    <main className="app-message">
      <p>{t("world.placeholder")}</p>
      <a href="#/">{t("app.back_home")}</a>
    </main>
  );
}
