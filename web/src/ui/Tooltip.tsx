import { useEffect, useId, useLayoutEffect, useRef, useState, type ReactElement, type ReactNode } from "react";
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
  readonly side: "top" | "bottom";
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

interface TooltipProps {
  /** 提示内容（已过文案表）。 */
  readonly content: ReactNode;
  readonly children: ReactNode;
  /** 锚点撑满父元素（技能格、物品格这类固定大小的格子）。 */
  readonly block?: boolean;
  /** 常开（样张页预览用）：不等悬停，提示框就地显示在锚点上方。 */
  readonly open?: boolean;
}

// 提示框：悬停超过延迟或键盘聚焦时出现，移开、失焦立即消失；位置按视口夹取，放不下时翻到下方。
export function Tooltip({ content, children, block = false, open: pinned = false }: TooltipProps): ReactElement {
  const id = useId();
  const [hovered, setOpen] = useState(false);
  const open = pinned || hovered;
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
    setPlace(placeTooltip(a, t, { width: window.innerWidth, height: window.innerHeight }, config.tooltipGapPx));
  }, [open]);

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
      {open ? (
        <div ref={tip} id={id} role="tooltip" className={pinned ? "ui-tip ui-tip--pinned" : "ui-tip"} data-side={place?.side ?? "top"} style={style}>
          {content}
        </div>
      ) : null}
    </span>
  );
}
