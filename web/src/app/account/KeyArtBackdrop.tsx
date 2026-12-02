import type { ReactElement } from "react";
import type { AssetLoader } from "../../assets/loader";
import { rid } from "../../assets/manifest";
import { getImageLoader } from "../../assets/runtime";
import { ArtImage } from "../../ui";
import { Ambience } from "./Ambience";
import type { MotionState } from "./useMotionState";
import "./keyart.css";

// 只有这一张主视觉：压暗用 CSS（keyart.css 的 dim 滤镜与暗晕），不另加载压暗版图片。
/** full：登录与启动检查用主视觉；dim：选角与建角用美术出的选角背景（总指挥 2026-12-02 通过），压暗用 CSS。 */
const BACKDROP = {
  full: rid("UI_LOGIN_KEYART_ILLUST_V001"),
  dim: rid("UI_ROLESELECT_BG_ILLUST_V001"),
} as const;

/** 选角与建角用的背景（选角背景图）：登录提交后就开始下载，进选角页时已在缓存里，不闪空白。 */
export function prefetchRosterBackdrop(loader: Pick<AssetLoader<HTMLImageElement>, "get"> = getImageLoader()): void {
  void loader.get(BACKDROP.dim);
}

interface KeyArtBackdropProps {
  /** full：登录与启动检查；dim：选角与建角（同一张图加 CSS 压暗，不抢前景）。 */
  readonly variant: "full" | "dim";
  /** 给了且动效开时，叠一层动态氛围（登录用云雾流星，选角建角用花瓣灯笼）；启动检查不给。 */
  readonly motion?: MotionState;
}

// 账号界面的整屏背景。主视觉图到位前（清单里是占位或没有条目），由 CSS 画的夜空、远山、雾气与暗角顶上；
// 图片不进脚本包，按 ID 从资源清单懒加载，到了淡入盖住 CSS 远山。
export function KeyArtBackdrop({ variant, motion }: KeyArtBackdropProps): ReactElement {
  return (
    <div className="keyart" data-variant={variant} aria-hidden="true">
      <div className="keyart__sky">
        <span className="keyart__moon" />
        <span className="keyart__range keyart__range--far" />
        <span className="keyart__band" />
        <span className="keyart__range keyart__range--mid" />
        <span className="keyart__range keyart__range--near" />
      </div>
      <ArtImage id={BACKDROP[variant]} className="keyart__img" />
      <div className="keyart__mist" />
      {motion?.motion === true ? <Ambience scene={variant === "full" ? "login" : "roster"} paused={motion.paused} /> : null}
      {variant === "full" ? <div className="keyart__quiet" /> : null}
      <div className="keyart__vignette" />
    </div>
  );
}
