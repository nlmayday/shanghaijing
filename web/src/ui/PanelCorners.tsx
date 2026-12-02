import type { ReactElement } from "react";
import { rid } from "../assets/manifest";
import { useImageAsset } from "../assets/react";
import "./panel-corners.css";

/** 面板角花：一张图（左上角朝向），旋转复用到四角。 */
export const PANEL_CORNER_ART = rid("UI_CORNER_C_DECOR_V002");

const CORNERS = ["tl", "tr", "br", "bl"] as const;

/**
 * 面板四角的角花图层。图没到（或只是占位）时什么都不画，面板自己的 CSS 角线照常显示；
 * 图到了（panel-corners.css 的 :has 规则）就让 CSS 角线让位。装饰图，对读屏隐藏，不拦指针。
 * 不带 data-asset-id：它不是面板内容图，避免干扰按资源 ID 查内容图的代码与测试。
 */
export function PanelCorners(): ReactElement {
  const asset = useImageAsset(PANEL_CORNER_ART);
  const ready = asset.status === "ready" && !asset.placeholder;
  return (
    <span className="ui-corners" aria-hidden="true" data-corner-art={ready ? "ready" : "none"}>
      {ready
        ? CORNERS.map((c) => <img key={c} className={`ui-corners__c ui-corners__c--${c}`} src={asset.value.src} alt="" draggable={false} />)
        : null}
    </span>
  );
}
