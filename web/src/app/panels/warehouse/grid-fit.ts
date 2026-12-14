// 格子区按整行定高（总指挥 2026-12-14：仓库格子区最后一行不能被切，左右两块格子区底边对齐）。
// 格子区放在一个占满剩余高度的盒子里、贴盒子底边；盒子高度里放得下几整行，格子区就给几行的高度，零头留在格子区上方。
import { useLayoutEffect, useState, type RefObject } from "react";

/** 可用高度里能放下的整行总高；尺寸还没量出来时为 null（不限高）。至少一行。 */
export function wholeRowsHeight(available: number, rowPx: number, gapPx: number): number | null {
  if (available <= 0 || rowPx <= 0) return null;
  const rows = Math.max(1, Math.floor((available + gapPx) / (rowPx + gapPx)));
  return rows * rowPx + (rows - 1) * gapPx;
}

/** 量盒子高度与格子区的行高、行距，盒子尺寸变化时重算（窗口缩放、提示行出现或消失）。 */
export function useWholeRows(box: RefObject<HTMLElement | null>, grid: RefObject<HTMLElement | null>): number | null {
  const [height, setHeight] = useState<number | null>(null);
  useLayoutEffect(() => {
    const b = box.current;
    const g = grid.current;
    if (b === null || g === null || typeof ResizeObserver === "undefined") return undefined;
    const measure = (): void => {
      const cs = getComputedStyle(g);
      const row = Number.parseFloat(cs.gridAutoRows);
      const gap = Number.parseFloat(cs.rowGap) || 0;
      // 盒子里格子区上方的说明行（首次空）占掉的高度不算可用高度。
      const lead = [...b.children].filter((c) => c !== g).reduce((sum, c) => {
        const s = getComputedStyle(c);
        return sum + (c as HTMLElement).offsetHeight + Number.parseFloat(s.marginTop || "0") + Number.parseFloat(s.marginBottom || "0");
      }, 0);
      setHeight(wholeRowsHeight(b.clientHeight - lead, Number.isFinite(row) ? row : 0, gap));
    };
    measure();
    const ro = new ResizeObserver(measure);
    ro.observe(b);
    return () => ro.disconnect();
  }, [box, grid]);
  return height;
}
