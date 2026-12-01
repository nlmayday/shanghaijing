import { useCallback, useLayoutEffect, useRef, useState, type ReactElement, type ReactNode, type RefObject } from "react";
import { cssNumbers } from "./css-vars";
import { StateView } from "./StateView";
import type { ViewState } from "./types";
import "./virtual-list.css";

interface VirtualListBase<T> {
  /** 无障碍名称（已过文案表）。 */
  readonly label: string;
  readonly items: readonly T[];
  /** 行高，设计单位（乘 --u 得到像素）。 */
  readonly rowHeightU: number;
  /** 列表可视高度，设计单位。 */
  readonly heightU: number;
  /** 可视区上下各多渲染的行数。 */
  readonly overscan?: number;
  readonly renderRow: (item: T, index: number) => ReactNode;
  readonly getKey?: (item: T, index: number) => string;
}

export type VirtualListProps<T> = VirtualListBase<T> & ViewState;

const DEFAULT_OVERSCAN = 4;

interface Metrics {
  readonly scrollTop: number;
  readonly viewportPx: number;
  readonly rowPx: number;
}

export interface RowRange {
  readonly start: number;
  readonly end: number;
}

/** 可见行区间 [start, end)：滚动位置所在行起，铺满可视高度，上下各加 overscan 行。 */
export function visibleRange(m: Metrics, count: number, overscan: number): RowRange {
  const rowPx = m.rowPx > 0 ? m.rowPx : 1;
  const first = Math.floor(m.scrollTop / rowPx);
  const shown = Math.ceil(m.viewportPx / rowPx) + 1;
  return { start: Math.max(0, first - overscan), end: Math.min(count, first + shown + overscan) };
}

// 行高用探针元素量出实际像素（--u 随视口缩放）；量不到（无布局环境）时按 1 单位 = 1 像素。
function useMetrics(rowHeightU: number): { list: RefObject<HTMLDivElement>; probe: RefObject<HTMLSpanElement>; metrics: Metrics; measure: () => void } {
  const list = useRef<HTMLDivElement>(null);
  const probe = useRef<HTMLSpanElement>(null);
  const [metrics, setMetrics] = useState<Metrics>({ scrollTop: 0, viewportPx: 0, rowPx: rowHeightU });
  const measure = useCallback((): void => {
    const el = list.current;
    if (!el) return;
    const measured = probe.current?.getBoundingClientRect().height ?? 0;
    setMetrics({ scrollTop: el.scrollTop, viewportPx: el.clientHeight, rowPx: measured > 0 ? measured : rowHeightU });
  }, [rowHeightU]);
  useLayoutEffect(measure, [measure]);
  return { list, probe, metrics, measure };
}

// 虚拟滚动列表（P2-C02）：固定行高，只渲染可见行与预留行，适合上万条的账本、背包、市场列表。
export function VirtualList<T>(props: VirtualListProps<T>): ReactElement {
  const { label, items, rowHeightU, heightU, overscan = DEFAULT_OVERSCAN, renderRow, getKey } = props;
  const { list, probe, metrics, measure } = useMetrics(rowHeightU);
  const frame = cssNumbers({ "--vl-h": heightU, "--vl-row": rowHeightU, "--vl-count": items.length });
  if (props.view !== "ready") {
    return (
      <div className="ui-vlist ui-vlist--state" data-state={props.view} style={frame}>
        <StateView state={props} />
      </div>
    );
  }
  const { start, end } = visibleRange(metrics, items.length, overscan);
  const rows = items.slice(start, end).map((item, i) => {
    const index = start + i;
    return (
      <div key={getKey ? getKey(item, index) : index} className="ui-vlist__row" role="listitem" aria-setsize={items.length} aria-posinset={index + 1} style={cssNumbers({ "--vl-i": index })}>
        {renderRow(item, index)}
      </div>
    );
  });
  return (
    <div ref={list} className="ui-vlist" role="list" aria-label={label} data-state="ready" style={frame} tabIndex={0} onScroll={measure}>
      <span ref={probe} className="ui-vlist__probe" aria-hidden="true" />
      <div className="ui-vlist__spacer">{rows}</div>
    </div>
  );
}
