// HUD 里不用位图的图标：目标切换、设置、网络三态（内联 SVG，颜色由样式取 tokens）。
// 小地图的三种标记在 MiniMap.tsx 里直接画。
import type { ReactElement } from "react";
import type { NetLevel } from "./hud-types";

const BARS: readonly { readonly x: number; readonly h: number }[] = [
  { x: 2, h: 5 },
  { x: 8, h: 9 },
  { x: 14, h: 13 },
];

/** 网络三态：正常三格实心；弱网两格实心、第三格空心；断开三格空心加斜线。形状不同，不只靠颜色。 */
export function NetIcon({ level }: { readonly level: NetLevel }): ReactElement {
  const filledCount = level === "ok" ? 3 : level === "weak" ? 2 : 0;
  return (
    <svg className="hud-icon hud-icon--net" data-level={level} viewBox="0 0 20 16" aria-hidden="true" focusable="false">
      {BARS.map((bar, i) => (
        <rect key={bar.x} className={i < filledCount ? "hud-icon__solid" : level === "reconnecting" ? "hud-icon__dashed" : "hud-icon__hollow"} x={bar.x} y={15 - bar.h} width={4} height={bar.h} rx={1} />
      ))}
      {level === "down" ? <line className="hud-icon__slash" x1={1} y1={1} x2={19} y2={15} /> : null}
    </svg>
  );
}

/** 目标切换：准星。 */
export function CycleIcon(): ReactElement {
  return (
    <svg className="hud-icon" viewBox="0 0 24 24" aria-hidden="true" focusable="false">
      <circle className="hud-icon__line" cx={12} cy={12} r={6} />
      <path className="hud-icon__line" d="M12 2v5M12 17v5M2 12h5M17 12h5" />
      <circle className="hud-icon__solid" cx={12} cy={12} r={1.6} />
    </svg>
  );
}

/** 设置：齿轮（外圈虚线代表齿）。 */
export function SettingsIcon(): ReactElement {
  return (
    <svg className="hud-icon" viewBox="0 0 24 24" aria-hidden="true" focusable="false">
      <circle className="hud-icon__teeth" cx={12} cy={12} r={9} />
      <circle className="hud-icon__line" cx={12} cy={12} r={6.5} />
      <circle className="hud-icon__line" cx={12} cy={12} r={2.6} />
    </svg>
  );
}

/** 回城：一道向下的门洞加回转箭头（线描，颜色取样式）。 */
export function RecallIcon(): ReactElement {
  return (
    <svg className="hud-icon" viewBox="0 0 24 24" aria-hidden="true" focusable="false">
      <path className="hud-icon__line" d="M6 21V10a6 6 0 0 1 12 0v11" />
      <path className="hud-icon__line" d="M9 15l3 3 3-3M12 9v9" />
    </svg>
  );
}

/** 系统菜单：三道横线。 */
export function MenuIcon(): ReactElement {
  return (
    <svg className="hud-icon" viewBox="0 0 24 24" aria-hidden="true" focusable="false">
      <path className="hud-icon__line" d="M5 7h14M5 12h14M5 17h14" />
    </svg>
  );
}
