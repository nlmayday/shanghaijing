import type { ReactElement, ReactNode } from "react";
import { cssNumbers } from "../../../ui/css-vars";
import { DOCK_PUSH_K, rectById } from "./hud-layout";

/** 按 hud-layout.ts 的规格定位的一格；位置与尺寸经 CSS 变量传给 hud.css。 */
/** size 给了就按它定宽高（玩家调过的聊天框），不再按下边带封顶。 */
export function Slot({ id, children, active, size }: { readonly id: string; readonly children: ReactNode; readonly active?: boolean; readonly size?: { readonly w: number; readonly h: number } }): ReactElement {
  const base = rectById(id);
  const r = size === undefined ? base : { ...base, w: size.w, h: size.h, capCenter: false };
  return (
    <div
      className="hud__slot"
      data-testid={`hud-slot-${id}`}
      data-anchor={r.anchor}
      {...(active !== undefined ? { "data-active": active } : {})}
      {...(r.dockPush === true ? { "data-push": "dock" } : {})}
      {...(r.capCenter === true ? { "data-cap": "center" } : {})}
      style={cssNumbers({ "--hx": r.x, "--hy": r.y, "--hw": r.w, "--hh": r.h, ...(r.dockPush === true ? { "--hpk": DOCK_PUSH_K } : {}) })}
    >
      {children}
    </div>
  );
}
