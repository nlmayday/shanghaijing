import type { ReactElement, ReactNode } from "react";
import type { ResourceId } from "../assets/manifest";
import { useImageAsset } from "../assets/react";
import "./shared.css";
import "./icon.css";

interface IconProps {
  /** 只收资源 ID，不收文件路径。 */
  readonly id: ResourceId;
  /** 无障碍名称（已经过文案表）。 */
  readonly label: string;
  /** 图未就绪（加载中、清单里没有、加载失败）时画的内容；不给时画资源 ID 的域前缀。 */
  readonly fallback?: ReactNode;
}

// 图标：按资源 ID 从资源清单取图；加载中、清单里没有、加载失败都显示同一种占位，不留空白。
export function Icon({ id, label, fallback }: IconProps): ReactElement {
  const asset = useImageAsset(id);
  if (asset.status === "ready") {
    return (
      <span className="ui-icon" data-asset-state="ready" data-placeholder={asset.placeholder} role="img" aria-label={label}>
        <img className="ui-icon__img" src={asset.value.src} alt="" draggable={false} />
      </span>
    );
  }
  return (
    <span className="ui-icon ui-icon--fallback" data-asset-state={asset.status} role="img" aria-label={label}>
      {fallback ?? id.split("_")[0]}
    </span>
  );
}
