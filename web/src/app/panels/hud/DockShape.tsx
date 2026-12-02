import { useId, type ReactElement } from "react";

// 技能底座外形（DEC-2026-167 方案 C）：两端向外鼓出的月弧侧边、上缘中间略高的弧形，上缘一道金线。
// SVG 就是最终实现（总指挥 2026-12-02：能用 CSS/SVG 做的不用图）；按格子拉伸（preserveAspectRatio="none"），描边不随拉伸变粗。
// 颜色全在样式里取 tokens（渐变的两个色标用 stop-color）。
const BODY = "M 8 100 Q -6 62 4 24 Q 50 -4 96 24 Q 106 62 92 100 Z";
const RIM = "M 4 24 Q 50 -4 96 24";
const RIM_INNER = "M 10 30 Q 50 6 90 30";

export function DockShape(): ReactElement {
  const fill = `dock-fill-${useId().replace(/:/gu, "")}`;
  return (
    <svg className="hud-dock__shape" viewBox="0 0 100 100" preserveAspectRatio="none" aria-hidden="true" focusable="false">
      <defs>
        <linearGradient id={fill} x1="0" y1="0" x2="0" y2="1">
          <stop className="hud-dock__stop-top" offset="0" />
          <stop className="hud-dock__stop-bottom" offset="1" />
        </linearGradient>
      </defs>
      <path className="hud-dock__body" data-part="dock-body" d={BODY} fill={`url(#${fill})`} />
      <path className="hud-dock__rim" data-part="dock-rim" d={RIM} />
      <path className="hud-dock__rim hud-dock__rim--inner" d={RIM_INNER} />
    </svg>
  );
}
