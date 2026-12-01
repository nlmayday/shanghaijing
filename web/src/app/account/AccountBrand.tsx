import type { ReactElement } from "react";
import { rid } from "../../assets/manifest";
import { t } from "../../i18n";
import { ArtImage } from "../../ui";

/** 四门派徽记，顺序同门派表（data/config/class/classes.yaml）。 */
const SECT_EMBLEMS = ["QMJ", "ZYW", "BCD", "WLY"].map((code) => rid(`UI_${code}_DEFAULT_EMBLEM_V001`));

// 登录与启动检查左侧的标题区：金色宋体标题、两端渐隐的金线、四门派徽记一行（装饰，图未到时只剩标题与金线）。
export function AccountBrand(): ReactElement {
  return (
    <div className="acct-brand">
      <h1 className="acct-title">{t("loc.ui.login.title")}</h1>
      <span className="acct-divider" aria-hidden="true" />
      <span className="acct-emblems" aria-hidden="true">
        {SECT_EMBLEMS.map((id) => (
          <ArtImage key={id} id={id} className="acct-emblem" />
        ))}
      </span>
    </div>
  );
}
