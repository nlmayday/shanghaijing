// 滚动区“下方还有内容”的判断与挂钩（窗口规格 5：超出时要看得出能滚，总指挥 2026-12-16）。
// 有更多内容时给滚动元素挂 data-overflow，样式据此做底部渐隐；滚到底或内容没超出时去掉。
import { useLayoutEffect, useState, type RefObject } from "react";

export interface ScrollBox {
  readonly scrollHeight: number;
  readonly clientHeight: number;
  readonly scrollTop: number;
}

/** 下方还有没看到的内容（容 1 像素的小数误差）。 */
export function hasMoreBelow(box: ScrollBox): boolean {
  return box.scrollTop + box.clientHeight < box.scrollHeight - 1;
}

/** 量滚动元素：尺寸变化与滚动时重算。 */
export function useMoreBelow(ref: RefObject<HTMLElement | null>): boolean {
  const [more, setMore] = useState(false);
  useLayoutEffect(() => {
    const el = ref.current;
    if (el === null) return undefined;
    const measure = (): void => setMore(hasMoreBelow(el));
    measure();
    el.addEventListener("scroll", measure, { passive: true });
    const observer = typeof ResizeObserver === "undefined" ? null : new ResizeObserver(measure);
    observer?.observe(el);
    for (const child of el.children) observer?.observe(child);
    return () => {
      el.removeEventListener("scroll", measure);
      observer?.disconnect();
    };
  }, [ref]);
  return more;
}
