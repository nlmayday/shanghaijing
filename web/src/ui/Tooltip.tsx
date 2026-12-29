import { useEffect, useId, useLayoutEffect, useRef, useState, type ReactElement, type ReactNode } from "react";
import { createPortal } from "react-dom";
import { cssNumbers } from "./css-vars";
import config from "./ui-config.json";
import "./tooltip.css";

export interface Rect {
  readonly left: number;
  readonly top: number;
  readonly width: number;
  readonly height: number;
}

export interface TooltipPlacement {
  readonly left: number;
  readonly top: number;
  readonly side: "top" | "bottom" | "right" | "left";
}

/** 提示框位置（视口像素）：默认在锚点上方居中；上方放不下翻到下方；左右夹在视口内。 */
export function placeTooltip(anchor: Rect, tip: { width: number; height: number }, view: { width: number; height: number }, gap: number): TooltipPlacement {
  const above = anchor.top - gap - tip.height;
  const side = above >= gap ? "top" : "bottom";
  const top = side === "top" ? above : anchor.top + anchor.height + gap;
  const centered = anchor.left + anchor.width / 2 - tip.width / 2;
  const left = Math.min(Math.max(centered, gap), view.width - gap - tip.width);
  return { left, top, side };
}

/** 提示框放在容器（菜单、列表）旁边：默认右侧、与锚点行顶齐平，右侧放不下放左侧；上下夹在视口内。不盖住容器里的其他行。 */
export function placeBeside(anchor: Rect, box: Rect, tip: { width: number; height: number }, view: { width: number; height: number }, gap: number): TooltipPlacement {
  const right = box.left + box.width + gap;
  const side = right + tip.width <= view.width - gap ? "right" : "left";
  const left = side === "right" ? right : box.left - gap - tip.width;
  const top = Math.min(Math.max(anchor.top, gap), view.height - gap - tip.height);
  return { left, top, side };
}

interface TooltipProps {
  /** 提示内容（已过文案表）。 */
  readonly content: ReactNode;
  readonly children: ReactNode;
  /** 锚点撑满父元素（技能格、物品格这类固定大小的格子）。 */
  readonly block?: boolean;
  /** 常开（样张页预览用）：不等悬停，提示框就地显示在锚点上方。 */
  readonly open?: boolean;
  /** 放在锚点最近的这个容器（CSS 选择器）旁边，而不是锚点上方：列表行的提示不盖住其他行。 */
  readonly besideClosest?: string;
  /** 暂时不显示（同一处正显示别的提示，如技能键的禁用原因）；悬停状态保留，恢复后仍悬停就重新显示。 */
  readonly suppressed?: boolean;
}

// 提示框：悬停超过延迟或键盘聚焦时出现，移开、失焦立即消失；位置按视口夹取，放不下时翻到下方。
export function Tooltip({ content, children, block = false, open: pinned = false, besideClosest, suppressed = false }: TooltipProps): ReactElement {
  const id = useId();
  const [hovered, setOpen] = useState(false);
  const open = !suppressed && (pinned || hovered);
  const [place, setPlace] = useState<TooltipPlacement | null>(null);
  const timer = useRef(0);
  const anchor = useRef<HTMLSpanElement>(null);
  const tip = useRef<HTMLDivElement>(null);

  const hide = (): void => {
    window.clearTimeout(timer.current);
    setOpen(false);
  };
  const showLater = (): void => {
    window.clearTimeout(timer.current);
    timer.current = window.setTimeout(() => setOpen(true), config.tooltipDelayMs);
  };
  useEffect(() => () => window.clearTimeout(timer.current), []);

  useLayoutEffect(() => {
    if (!open || pinned || !anchor.current || !tip.current) return;
    const a = anchor.current.getBoundingClientRect();
    const t = tip.current.getBoundingClientRect();
    const view = { width: window.innerWidth, height: window.innerHeight };
    const box = besideClosest === undefined ? null : anchor.current.closest(besideClosest);
    setPlace(box === null ? placeTooltip(a, t, view, config.tooltipGapPx) : placeBeside(a, box.getBoundingClientRect(), t, view, config.tooltipGapPx));
  }, [open, pinned, besideClosest]);

  const style = place === null ? undefined : cssNumbers({ "--tip-x": place.left, "--tip-y": place.top });
  return (
    <span
      ref={anchor}
      className={block ? "ui-tip-anchor ui-tip-anchor--block" : "ui-tip-anchor"}
      aria-describedby={open ? id : undefined}
      onPointerEnter={showLater}
      onPointerLeave={hide}
      onFocus={() => setOpen(true)}
      onBlur={hide}
    >
      {children}
      {open && pinned ? (
        <div ref={tip} id={id} role="tooltip" className="ui-tip ui-tip--pinned" data-side={place?.side ?? "top"} style={style}>
          {content}
        </div>
      ) : null}
      {/* 悬停提示挂到页面顶层（巡检 2026-12-29）：窗口面板带 backdrop-filter，放在窗口里按视口算的位置会偏、会被切。 */}
      {open && !pinned
        ? createPortal(
            <div ref={tip} id={id} role="tooltip" className="ui-tip" data-viewport="hud-pc" data-side={place?.side ?? "top"} style={style}>
              {content}
            </div>,
            document.body,
          )
        : null}
    </span>
  );
}
