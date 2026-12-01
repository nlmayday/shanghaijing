import type { ReactElement } from "react";
import { rid } from "../../assets/manifest";
import { ArtImage } from "../../ui";
import "./keyart.css";

const KEYART = {
  full: rid("UI_LOGIN_KEYART_ILLUST_V001"),
  dim: rid("UI_LOGIN_KEYARTDIM_ILLUST_V001"),
} as const;

interface KeyArtBackdropProps {
  /** full：登录与启动检查；dim：选角与建角（低亮度版，不抢前景）。 */
  readonly variant: "full" | "dim";
}

// 账号界面的整屏背景。主视觉图到位前（清单里是占位或没有条目），由 CSS 画的夜空、远山、雾气与暗角顶上；
// 图片不进脚本包，按 ID 从资源清单懒加载，到了淡入盖住 CSS 远山。
export function KeyArtBackdrop({ variant }: KeyArtBackdropProps): ReactElement {
  return (
    <div className="keyart" data-variant={variant} aria-hidden="true">
      <div className="keyart__sky">
        <span className="keyart__moon" />
        <span className="keyart__range keyart__range--far" />
        <span className="keyart__band" />
        <span className="keyart__range keyart__range--mid" />
        <span className="keyart__range keyart__range--near" />
      </div>
      <ArtImage id={KEYART[variant]} className="keyart__img" />
      <div className="keyart__mist" />
      {variant === "full" ? <div className="keyart__quiet" /> : null}
      <div className="keyart__vignette" />
    </div>
  );
}
