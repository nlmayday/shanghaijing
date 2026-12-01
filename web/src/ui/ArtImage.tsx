import type { ReactElement } from "react";
import type { ResourceId } from "../assets/manifest";
import { useImageAsset } from "../assets/react";
import "./art-image.css";

interface ArtImageProps {
  /** 只收资源 ID，不收文件路径。 */
  readonly id: ResourceId;
  readonly className?: string;
  /** 有意义的图（例如门派立绘）给替代文字（已经过文案表）；不给即装饰图，对读屏隐藏。 */
  readonly alt?: string;
}

// 插画、立绘、徽记这类大图：只显示正式美术。占位、缺图、加载中、失败都不出图，
// 由外层元素自己的 CSS 底（渐变、纹样）顶上，不在画面里出现占位文字图。图片不进脚本包，按需加载。
export function ArtImage({ id, className, alt }: ArtImageProps): ReactElement {
  const asset = useImageAsset(id);
  const shown = asset.status === "ready" && !asset.placeholder;
  const state = asset.status === "ready" && asset.placeholder ? "placeholder" : asset.status;
  const cls = className === undefined ? "ui-art" : `ui-art ${className}`;
  return (
    <span className={cls} data-asset-id={id} data-asset-state={state} aria-hidden={alt === undefined ? true : undefined}>
      {shown ? <img className="ui-art__img" src={asset.value.src} alt={alt ?? ""} draggable={false} /> : null}
    </span>
  );
}
