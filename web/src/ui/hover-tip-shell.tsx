// 悬停提示的外壳（P2-C02）：移上即出、跟随光标、移开即消失；锚点不占盒子（display: contents），不改格子布局。
// 提示框挂到页面顶层（巡检 2026-12-29）：窗口面板带 backdrop-filter，会成为固定定位的参照并裁掉溢出，放在窗口里会偏位、被切。
// 内容由调用方给（物品卡片静态或懒加载），外壳本身不引物品提示的组件。
import { useLayoutEffect, useRef, useState, type PointerEvent, type ReactElement, type ReactNode, type RefObject } from "react";
import { createPortal } from "react-dom";
import { cssNumbers } from "./css-vars";
import config from "./ui-config.json";
import "./tooltip.css";

export interface Point {
  readonly x: number;
  readonly y: number;
}

/** 提示框放在光标右下；右边放不下翻到光标左边，下面放不下往上推；始终夹在视口内（视口像素）。 */
export function placeAtCursor(cursor: Point, tip: { readonly width: number; readonly height: number }, view: { readonly width: number; readonly height: number }, gap: number): { readonly left: number; readonly top: number } {
  const right = cursor.x + gap;
  const left = right + tip.width <= view.width - gap ? right : cursor.x - gap - tip.width;
  const top = Math.min(cursor.y + gap, view.height - gap - tip.height);
  return { left: Math.max(gap, left), top: Math.max(gap, top) };
}

const pointOf = (e: PointerEvent<HTMLElement>): Point => ({ x: Number.isFinite(e.clientX) ? e.clientX : 0, y: Number.isFinite(e.clientY) ? e.clientY : 0 });

/**
 * 按光标放置：第一次画在 (0,0) 时量一次实际位置，有祖先改变了固定定位的参照（滤镜、变换）时记下偏差，之后每次都减掉，
 * 保证落在视口里。关掉后清空，下次打开重新量。
 */
function useCursorPlacement(cursor: Point | null): { readonly ref: RefObject<HTMLDivElement>; readonly style: ReturnType<typeof cssNumbers> | undefined } {
  const ref = useRef<HTMLDivElement>(null);
  const shift = useRef<Point | null>(null);
  const [place, setPlace] = useState<{ readonly left: number; readonly top: number } | null>(null);
  useLayoutEffect(() => {
    const el = ref.current;
    if (cursor === null || el === null) {
      shift.current = null;
      setPlace(null);
      return;
    }
    const rect = el.getBoundingClientRect();
    if (shift.current === null) shift.current = { x: rect.left, y: rect.top };
    const want = placeAtCursor(cursor, rect, { width: window.innerWidth, height: window.innerHeight }, config.tooltipGapPx);
    setPlace({ left: want.left - shift.current.x, top: want.top - shift.current.y });
  }, [cursor]);
  return { ref, style: place === null ? undefined : cssNumbers({ "--tip-x": place.left, "--tip-y": place.top }) };
}

export interface HoverTipShellProps {
  /** 是否有内容（卡片或说明）；没有就不出提示。 */
  readonly hasContent: boolean;
  /** 提示框里的内容。 */
  readonly content: ReactNode;
  /** 暂时不显示（同一处正显示别的提示）。 */
  readonly suppressed?: boolean;
  readonly children: ReactNode;
}

export function HoverTipShell({ hasContent, content, suppressed = false, children }: HoverTipShellProps): ReactElement {
  const [cursor, setCursor] = useState<Point | null>(null);
  const open = cursor !== null && hasContent && !suppressed;
  const { ref, style } = useCursorPlacement(open ? cursor : null);
  return (
    <span className="ui-hover-tip-anchor" onPointerEnter={(e) => setCursor(pointOf(e))} onPointerMove={(e) => setCursor(pointOf(e))} onPointerLeave={() => setCursor(null)}>
      {children}
      {open
        ? createPortal(
            <div ref={ref} role="tooltip" className="ui-hover-tip" data-viewport="hud-pc" style={style} data-placed={style === undefined ? undefined : true}>
              {content}
            </div>,
            document.body,
          )
        : null}
    </span>
  );
}

const present = <T,>(v: T | null | undefined): v is T => v !== null && v !== undefined;

/** 有没有可显示的内容：卡片或说明至少一样。 */
export const hasTipContent = (tip: unknown, extra: ReactNode): boolean => present(tip) || present(extra);

/** 提示框内容：卡片（card 画）在上，说明在下。ItemHoverTip 与 LazyItemHoverTip 共用。 */
export function tipContent<T>(tip: T | null | undefined, extra: ReactNode, card: (tip: T) => ReactNode): ReactNode {
  return (
    <>
      {present(tip) ? card(tip) : null}
      {present(extra) ? <div className="ui-hover-tip__extra">{extra}</div> : null}
    </>
  );
}
