import { useCallback, useEffect, useRef, useState, type ReactElement, type ReactNode } from "react";
import { t } from "../i18n";
import { cssNumbers } from "./css-vars";
import { Tooltip } from "./Tooltip";
import "./window-parts.css";

// 窗口通用规格（WINDOW_SPEC.md）的通用零件：标题旁“?”说明、图标按钮、一行工具条、统一格子区。

/** 标题旁的“?”：说明文字一律收进这里，不占正文（规格 4）。悬停或聚焦显示。 */
export function HelpTip({ text }: { readonly text: string }): ReactElement {
  return (
    <Tooltip content={<span className="ui-help-tip__text">{text}</span>}>
      <button type="button" className="ui-help-tip" aria-label={t("loc.ui.common.help")}>
        <span aria-hidden="true">?</span>
      </button>
    </Tooltip>
  );
}

export type IconGlyph = "search" | "sort";

// 图标画成内联 SVG（界面尽量 CSS/SVG，不用图片），线条颜色取 currentColor。
const GLYPHS: Record<IconGlyph, ReactElement> = {
  search: (
    <svg viewBox="0 0 16 16" aria-hidden="true" focusable="false">
      <circle cx="7" cy="7" r="4.5" />
      <path d="M10.4 10.4 14 14" />
    </svg>
  ),
  sort: (
    <svg viewBox="0 0 16 16" aria-hidden="true" focusable="false">
      <path d="M3 4h10M3 8h7M3 12h4" />
    </svg>
  ),
};

export interface IconButtonProps {
  readonly icon: IconGlyph;
  /** 无障碍名与悬停提示。 */
  readonly label: string;
  readonly onPress: () => void;
  /** 开关类按钮（如搜索框展开）的按下态。 */
  readonly pressed?: boolean;
  readonly disabled?: boolean;
}

/** 工具条上的图标按钮（规格 2：搜索、整理做成图标按钮）。 */
export function IconButton({ icon, label, onPress, pressed, disabled = false }: IconButtonProps): ReactElement {
  return (
    <button type="button" className="ui-icon-btn" aria-label={label} title={label} aria-pressed={pressed} aria-disabled={disabled} disabled={disabled} onClick={onPress}>
      {GLYPHS[icon]}
    </button>
  );
}

export interface WindowToolbarProps {
  /** 左侧一行小字信息，如容量“4/140”。 */
  readonly info?: ReactNode;
  /** 中间的筛选（小页签或分段按钮）。 */
  readonly filter?: ReactNode;
  /** 右侧图标按钮。 */
  readonly children?: ReactNode;
}

/** 一行工具条（规格 2）：容量、筛选、搜索与整理同一行，高 32。 */
export function WindowToolbar({ info, filter, children }: WindowToolbarProps): ReactElement {
  return (
    <div className="ui-win-toolbar" role="toolbar">
      {info === undefined ? null : <span className="ui-win-toolbar__info">{info}</span>}
      {filter === undefined ? null : <div className="ui-win-toolbar__filter">{filter}</div>}
      <div className="ui-win-toolbar__actions">{children}</div>
    </div>
  );
}

export interface SlotGridProps {
  readonly cols: number;
  /** 不滚动时可见的行数；格子多于 cols×rows 时这一层内滚动。 */
  readonly rows: number;
  readonly label: string;
  readonly children?: ReactNode;
}

/** 格子区（规格 3）：格子大小全游戏统一（--win-slot），宽度按列数算死，只有这一层滚动。 */
/** 格子区下面还有没露出来的格子（没滚到底）：下沿渐隐，告诉玩家可以往下滚（总指挥 2026-12-28）。 */
function useMoreBelow(): { readonly ref: (el: HTMLDivElement | null) => void; readonly more: boolean; readonly onScroll: () => void } {
  const node = useRef<HTMLDivElement | null>(null);
  const [more, setMore] = useState(false);
  const measure = useCallback((): void => {
    const el = node.current;
    if (el !== null) setMore(el.scrollTop + el.clientHeight < el.scrollHeight - 1);
  }, []);
  const ref = useCallback((el: HTMLDivElement | null): void => {
    node.current = el;
    measure();
  }, [measure]);
  useEffect(() => {
    const el = node.current;
    if (el === null || typeof ResizeObserver === "undefined") return undefined;
    const ro = new ResizeObserver(measure);
    ro.observe(el);
    return () => ro.disconnect();
  }, [measure]);
  return { ref, more, onScroll: measure };
}

export function SlotGrid({ cols, rows, label, children }: SlotGridProps): ReactElement {
  const below = useMoreBelow();
  return (
    <div ref={below.ref} onScroll={below.onScroll} data-more-below={below.more ? true : undefined} className="ui-slot-grid" role="group" aria-label={label} style={cssNumbers({ "--grid-cols": cols, "--grid-rows": rows })}>
      {children}
    </div>
  );
}

export interface SegmentOption {
  readonly id: string;
  readonly label: string;
}

export interface SegmentFilterProps {
  /** 无障碍名（例如“分类”）。 */
  readonly label: string;
  readonly options: readonly SegmentOption[];
  readonly active: string;
  readonly onChange: (id: string) => void;
}

/** 工具条中间的分类筛选（规格 3、4）：一组分段单选，不算页签，不占一行。 */
export function SegmentFilter({ label, options, active, onChange }: SegmentFilterProps): ReactElement {
  return (
    <div className="ui-seg" role="radiogroup" aria-label={label}>
      {options.map((o) => (
        <button key={o.id} type="button" role="radio" aria-checked={o.id === active} className="ui-seg__item" onClick={() => onChange(o.id)}>
          {o.label}
        </button>
      ))}
    </div>
  );
}
