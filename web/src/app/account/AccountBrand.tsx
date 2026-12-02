import type { ReactElement, ReactNode } from "react";
import { rid } from "../../assets/manifest";
import { t } from "../../i18n";
import { ArtImage } from "../../ui/ArtImage";

export const LOGIN_LOGO_ID = rid("UI_LOGO_DEFAULT_EMBLEM_V002");

// 登录、注册与启动检查顶部居中的标志区：标志图（V002）到了就显示图，没到时显示金色宋体标题兜底。
export function AccountBrand({ sweep = null }: { readonly sweep?: ReactNode }): ReactElement {
  return (
    <div className="acct-brand">
      <div className="acct-brand__mark">
        <ArtImage id={LOGIN_LOGO_ID} className="acct-brand__logo" />
        {sweep}
      </div>
      <h1 className="acct-title">{t("loc.ui.login.title")}</h1>
    </div>
  );
}
