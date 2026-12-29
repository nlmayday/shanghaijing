// 首领条与断线横幅为目标框加状态格让位（总指挥 2026-12-29）：按浏览器窗口宽度与玩家布局算出两者的 y，窗口变化时重算。
import { useContext, useEffect, useState } from "react";
import { bossBarY, netBannerY } from "./hud-layout";
import { HudLayoutContext } from "./hud-layout-context";

export interface TopAvoid {
  readonly bossY: number;
  /** 首领条是否下移了（世界提示据此往下让）。 */
  readonly bossLow: boolean;
  readonly netY: number;
}

function useViewWidth(): number {
  const [width, setWidth] = useState(() => window.innerWidth);
  useEffect(() => {
    const onResize = (): void => setWidth(window.innerWidth);
    window.addEventListener("resize", onResize);
    return () => window.removeEventListener("resize", onResize);
  }, []);
  return width;
}

export function useTopAvoid(hasTarget: boolean): TopAvoid {
  const { rects } = useContext(HudLayoutContext);
  const width = useViewWidth();
  const bossY = bossBarY(width, rects, hasTarget);
  return { bossY, bossLow: bossY !== bossBarY(width, rects, false), netY: netBannerY(bossY, rects) };
}
