import type { ReactElement } from "react";
import { t } from "../../../i18n";

// 占位面板：用来验证“每个系统面板单独分包”。正式面板从 P2 起按 Screen ID 实现。
export default function DemoPanel(): ReactElement {
  return (
    <main className="app-message">
      <h2>{t("panel.demo.title")}</h2>
      <a href="#/">{t("app.back_home")}</a>
    </main>
  );
}
