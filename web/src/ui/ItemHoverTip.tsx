// 物品格悬停提示（P2-C02 接线）：外壳见 hover-tip-shell，卡片见 ItemTipCard（静态引入）。
import type { ReactElement, ReactNode } from "react";
import { HoverTipShell, hasTipContent, tipContent } from "./hover-tip-shell";
import { ItemTipCard, type ItemTip } from "./ItemTipCard";

export { ItemTipCard, type ItemTip } from "./ItemTipCard";
export { placeAtCursor, type Point } from "./hover-tip-shell";

export interface ItemHoverTipProps {
  /** 提示内容；null 时只显示 extra（没有 extra 就不出提示）。 */
  readonly tip: ItemTip | null | undefined;
  /** 接在提示下方的说明（快捷栏的按键与清除说明）。 */
  readonly extra?: ReactNode;
  /** 暂时不显示（同一处正显示别的提示）。 */
  readonly suppressed?: boolean;
  readonly children: ReactNode;
}

export function ItemHoverTip({ tip, extra, suppressed = false, children }: ItemHoverTipProps): ReactElement {
  return (
    <HoverTipShell hasContent={hasTipContent(tip, extra)} content={tipContent(tip, extra, (t) => <ItemTipCard tip={t} />)} suppressed={suppressed}>
      {children}
    </HoverTipShell>
  );
}
