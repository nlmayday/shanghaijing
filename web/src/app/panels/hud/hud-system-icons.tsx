// 系统按钮与地图按钮的线描图标（内联 SVG，颜色取样式；正式图标素材到位后替换）。
import type { ReactElement } from "react";
import type { SYSTEM_IDS } from "./hud-layout";

export type SystemId = (typeof SYSTEM_IDS)[number];

/** 每个图标的线条（viewBox 24×24）。 */
const LINES: Readonly<Record<SystemId | "zoom-in" | "zoom-out" | "world", string>> = {
  // 人像：头与肩
  "sys-character": "M12 4a4 4 0 1 1 0 8a4 4 0 1 1 0-8M4 21c1-5 4-7 8-7s7 2 8 7",
  // 布袋：袋口与袋身
  "sys-bag": "M9 4h6l-2 4h-2zM7 9c-3 4-3 11 5 11s8-7 5-11z",
  // 书卷：两页
  "sys-skills": "M3 5c3-1 6-1 9 1v14c-3-2-6-2-9-1zM21 5c-3-1-6-1-9 1v14c3-2 6-2 9-1z",
  // 卷轴：纸面与两端
  "sys-quest": "M6 4h12v16H6zM4 4h4M16 20h4M9 9h6M9 13h6",
  // 旗：旗杆与旗面
  "sys-sect": "M6 21V3M6 4h12l-3 4l3 4H6",
  // 两人
  "sys-friends": "M8 6a3 3 0 1 1 0 6a3 3 0 1 1 0-6M2 20c1-4 3-6 6-6s5 2 6 6M16 7a3 3 0 1 1 0 6M15 14c3 0 5 2 6 6",
  // 屋檐与店铺
  "sys-shop": "M3 9l3-5h12l3 5zM5 9v11h14V9M10 20v-6h4v6",
  // 齿轮：外圈与轴
  settings: "M12 3v3M12 18v3M3 12h3M18 12h3M5.6 5.6l2.1 2.1M16.3 16.3l2.1 2.1M5.6 18.4l2.1-2.1M16.3 7.7l2.1-2.1M12 8a4 4 0 1 1 0 8a4 4 0 1 1 0-8",
  "zoom-in": "M10 4a6 6 0 1 1 0 12a6 6 0 1 1 0-12M15 15l5 5M7 10h6M10 7v6",
  "zoom-out": "M10 4a6 6 0 1 1 0 12a6 6 0 1 1 0-12M15 15l5 5M7 10h6",
  // 展开的地图：三折
  world: "M3 6l6-2l6 2l6-2v14l-6 2l-6-2l-6 2zM9 4v14M15 6v14",
};

export function SystemIcon({ id }: { readonly id: keyof typeof LINES }): ReactElement {
  return (
    <svg className="hud-icon hud-sys__icon" viewBox="0 0 24 24" aria-hidden="true" focusable="false">
      <path className="hud-icon__line" d={LINES[id]} />
    </svg>
  );
}
