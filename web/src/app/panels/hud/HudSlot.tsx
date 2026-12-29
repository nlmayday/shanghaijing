import { useContext, type ReactElement, type ReactNode } from "react";
import { cssNumbers } from "../../../ui/css-vars";
import { DOCK_PUSH_K, rectById } from "./hud-layout";
import { HudLayoutContext } from "./hud-layout-context";

/** 按 hud-layout.ts 的规格定位的一格；位置与尺寸经 CSS 变量传给 hud.css。 */
/** size 给了就按它定宽高（玩家调过的聊天框），不再按下边带封顶。 */
/** y 给了就用它代替布局里的 y（首领条与断线横幅为目标状态格让位，总指挥 2026-12-29）；lowered 时标 data-boss-low。 */
export function Slot({ id, children, active, size, y, lowered }: { readonly id: string; readonly children: ReactNode; readonly active?: boolean; readonly size?: { readonly w: number; readonly h: number }; readonly y?: number; readonly lowered?: boolean }): ReactElement {
  const layout = useContext(HudLayoutContext);
  const base = layout.rects.get(id) ?? rectById(id);
  const sized = size === undefined ? base : { ...base, w: size.w, h: size.h, capCenter: false };
  const r = y === undefined ? sized : { ...sized, y };
  // 玩家缩放过的块（UI-SET-002）：格子按缩放后的尺寸，内容按原尺寸排、整体缩放。
  const scale = layout.scale.get(id) ?? 1;
  return (
    <div
      className="hud__slot"
      data-testid={`hud-slot-${id}`}
      data-anchor={r.anchor}
      {...(active !== undefined ? { "data-active": active } : {})}
      {...(r.dockPush === true ? { "data-push": "dock" } : {})}
      {...(r.capCenter === true ? { "data-cap": "center" } : {})}
      {...(r.passThrough === true ? { "data-pass": "through" } : {})}
      {...(lowered === true ? { "data-boss-low": "true" } : {})}
      style={cssNumbers({ "--hx": r.x, "--hy": r.y, "--hw": r.w, "--hh": r.h, ...(r.dockPush === true ? { "--hpk": DOCK_PUSH_K } : {}), ...(scale === 1 ? {} : { "--hs": scale }) })}
    >
      {scale === 1 ? children : <div className="hud__slot-scale">{children}</div>}
    </div>
  );
}
