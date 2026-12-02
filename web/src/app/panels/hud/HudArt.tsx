// HUD 里少数以后会是图片的位置（总指挥 2026-12-02：能用 CSS 做的一律 CSS，只有这几样是图）：
// 系统按钮图标、头像外圈、小地图外圈、技能底座月弧端饰（一侧，另一侧镜像）、面板角花（一个，旋转复用）。
// 都按资源 ID 经资源清单懒加载；清单里还没有或没加载好时什么都不画，下面的 CSS/SVG 兜底照常显示。
import type { ReactElement } from "react";
import { rid, type ResourceId } from "../../../assets/manifest";
import type { SystemId } from "./hud-system-icons";
import type { HudIconRenderer } from "./hud-types";

export const HUD_ART = {
  avatarRing: rid("UI_PORTRAIT_C_DECOR_V002"),
  minimapRing: rid("UI_MINIMAP_C_DECOR_V002"),
  arcEnd: rid("UI_ACTIONBAREND_C_DECOR_V002"),
  panelCorner: rid("UI_CORNER_C_DECOR_V002"),
} as const;

export const SYSTEM_ICON_ART: Readonly<Record<SystemId, ResourceId>> = {
  "sys-character": rid("UI_SYSCHAR_C_ICON_V002"),
  "sys-bag": rid("UI_SYSBAG_C_ICON_V002"),
  "sys-skills": rid("UI_SYSSKILL_C_ICON_V002"),
  "sys-quest": rid("UI_SYSQUEST_C_ICON_V002"),
  "sys-sect": rid("UI_SYSGUILD_C_ICON_V002"),
  "sys-friends": rid("UI_SYSFRIEND_C_ICON_V002"),
  "sys-shop": rid("UI_SYSSHOP_C_ICON_V002"),
  settings: rid("UI_SYSSETTINGS_C_ICON_V002"),
};

export interface HudArtProps {
  readonly id: ResourceId;
  /** 位置名（样式按它定位与旋转），如 avatar-ring、corner-left。 */
  readonly slot: string;
  readonly icon: HudIconRenderer;
}

/** 叠在 CSS 兜底之上的图片层：只有图加载好才显示（样式隐藏占位文字），不拦指针。 */
export function HudArt({ id, slot, icon }: HudArtProps): ReactElement {
  return (
    <span className="hud-art" data-art={slot} aria-hidden="true">
      {icon(id, "")}
    </span>
  );
}
