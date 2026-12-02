import { useLayoutEffect, type RefObject } from "react";

const FIT_SLACK_PX = 2;

// 把一组内容（标志加面板）在父容器里整体缩小到放得下：父容器的上下内边距就是留白（样式里定，不少于 48 像素）。
// 只写 CSS 变量 --acct-fit（不重新渲染）；用 transform 缩放，不改布局高度，所以不会反复触发测量。
// 高度够就是 1，不放大。没有 ResizeObserver（测试环境）时不做事。
export function useFitScale(group: RefObject<HTMLElement | null>): void {
  useLayoutEffect(() => {
    const el = group.current;
    const parent = el?.parentElement;
    if (el == null || parent == null || typeof ResizeObserver === "undefined") return;
    const fit = (): void => {
      const style = getComputedStyle(parent);
      // 取整误差留 2 像素余量，保证留白不会被吃掉。
      const room = parent.clientHeight - parseFloat(style.paddingTop) - parseFloat(style.paddingBottom) - FIT_SLACK_PX;
      const need = el.offsetHeight;
      const scale = need > 0 && room > 0 ? Math.min(1, room / need) : 1;
      el.style.setProperty("--acct-fit", String(scale));
    };
    fit();
    const observer = new ResizeObserver(fit);
    observer.observe(parent);
    observer.observe(el);
    return () => observer.disconnect();
  }, [group]);
}
