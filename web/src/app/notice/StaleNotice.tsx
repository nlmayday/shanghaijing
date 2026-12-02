// 资源包与客户端构建不一致时提示刷新（P0-C06）。总指挥 2026-12-02：不挡屏幕正中，
// 改成右上角小地图下方的小提示条，可以关闭，方案 C 风格（深青底、细金边）。
import type { ReactElement } from "react";
import { t } from "../../i18n";
import "./stale-notice.css";

export interface StaleNoticeProps {
  readonly onRefresh: () => void;
  readonly onClose: () => void;
}

export function StaleNotice({ onRefresh, onClose }: StaleNoticeProps): ReactElement {
  return (
    <div className="stale-notice" role="status">
      <span className="stale-notice__text">{t("loc.ui.assets.stale")}</span>
      <button type="button" className="stale-notice__refresh" onClick={onRefresh}>
        {t("loc.ui.assets.refresh")}
      </button>
      <button type="button" className="stale-notice__close" aria-label={t("loc.ui.assets.dismiss")} onClick={onClose}>
        ×
      </button>
    </div>
  );
}
