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

/** 量滚动元素：滚动、尺寸变化、内容增删时重算（后来才渲染出来的子元素也纳入尺寸观察，总指挥 2026-12-26）。 */
export function useMoreBelow(ref: RefObject<HTMLElement | null>): boolean {
  const [more, setMore] = useState(false);
  useLayoutEffect(() => {
    const el = ref.current;
    if (el === null) return undefined;
    const measure = (): void => setMore(hasMoreBelow(el));
    measure();
    el.addEventListener("scroll", measure, { passive: true });
    const observer = typeof ResizeObserver === "undefined" ? null : new ResizeObserver(measure);
    const observeAll = (): void => {
      observer?.disconnect();
      observer?.observe(el);
      for (const child of el.children) observer?.observe(child);
    };
    observeAll();
    // 子元素增删（数据到了才出的列表、展开收起）：重新观察并重算。
    const mutations = typeof MutationObserver === "undefined" ? null : new MutationObserver(() => {
      observeAll();
      measure();
    });
    mutations?.observe(el, { childList: true, subtree: true, characterData: true });
    return () => {
      el.removeEventListener("scroll", measure);
      observer?.disconnect();
      mutations?.disconnect();
    };
  }, [ref]);
  return more;
}
