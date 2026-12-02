import type { ReactElement } from "react";
import { t } from "../../i18n";

// 登录与启动检查顶部居中的标志区：金色宋体标题。
export function AccountBrand(): ReactElement {
  return (
    <div className="acct-brand">
      <h1 className="acct-title">{t("loc.ui.login.title")}</h1>
    </div>
  );
}
