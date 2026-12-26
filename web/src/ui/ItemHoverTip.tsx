import { useLayoutEffect, useRef, useState, type PointerEvent, type ReactElement, type ReactNode, type RefObject } from "react";
import { ComparePanel, type ComparePanelProps, type CompareRow } from "./ComparePanel";
import { cssNumbers } from "./css-vars";
import { ItemTooltip, type ItemDetailView } from "./ItemTooltip";
import { StackTooltip, type StackDetailView } from "./StackTooltip";
import config from "./ui-config.json";
import "./item-tooltip.css";
import "./tooltip.css";

/**
 * 一件物品的提示内容（全部是服务端视图换成的显示数据）：装备给详情与可选的对比行（候选减已穿戴，逐项取自两件的 display_stats），
 * 堆叠给堆叠详情。背包、角色、仓库、商店、快捷栏都用这一份。
 */
export type ItemTip =
  | {
      readonly kind: "equipment";
      readonly detail: ItemDetailView;
      readonly compare?: readonly CompareRow[] | undefined;
      /** 服务端对比回复换成的面板状态（P2-C04）；给了就用它，不再用 compare。 */
      readonly compareView?: ComparePanelProps | undefined;
    }
  | { readonly kind: "stack"; readonly detail: StackDetailView };

/** 对比面板的结论：服务端没有给推荐，只列差值；各项都为 0 时写“两件属性相同”。 */
const compareRecommendation = (rows: readonly CompareRow[]): "equal" | "none" => (rows.length > 0 && rows.every((r) => r.delta === 0) ? "equal" : "none");

/** 提示卡片：装备详情（加对比）或堆叠详情。也用于背包选中详情区、角色窗口详情栏。 */
export function ItemTipCard({ tip }: { readonly tip: ItemTip }): ReactElement {
  if (tip.kind === "stack") return <StackTooltip view="ready" stack={tip.detail} />;
  return (
    <div className="ui-item-card">
      <ItemTooltip view="ready" item={tip.detail} />
      {tip.compareView !== undefined ? <ComparePanel {...tip.compareView} /> : tip.compare === undefined ? null : <ComparePanel view="ready" rows={tip.compare} recommendation={compareRecommendation(tip.compare)} />}
    </div>
  );
}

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

export interface ItemHoverTipProps {
  /** 提示内容；null 时只显示 extra（没有 extra 就不出提示）。 */
  readonly tip: ItemTip | null | undefined;
  /** 接在提示下方的说明（快捷栏的按键与清除说明）。 */
  readonly extra?: ReactNode;
  /** 暂时不显示（同一处正显示别的提示）。 */
  readonly suppressed?: boolean;
  readonly children: ReactNode;
}

// 物品格悬停提示（P2-C02 接线）：移上即出、跟随光标、移开即消失；锚点不占盒子（display: contents），不改格子布局。
export function ItemHoverTip({ tip, extra, suppressed = false, children }: ItemHoverTipProps): ReactElement {
  const [cursor, setCursor] = useState<Point | null>(null);
  const hasContent = (tip !== null && tip !== undefined) || (extra !== undefined && extra !== null);
  const open = cursor !== null && hasContent && !suppressed;
  const { ref, style } = useCursorPlacement(open ? cursor : null);
  return (
    <span className="ui-hover-tip-anchor" onPointerEnter={(e) => setCursor(pointOf(e))} onPointerMove={(e) => setCursor(pointOf(e))} onPointerLeave={() => setCursor(null)}>
      {children}
      {open ? (
        <div ref={ref} role="tooltip" className="ui-hover-tip" style={style} data-placed={style === undefined ? undefined : true}>
          {tip === null || tip === undefined ? null : <ItemTipCard tip={tip} />}
          {extra === undefined || extra === null ? null : <div className="ui-hover-tip__extra">{extra}</div>}
        </div>
      ) : null}
    </span>
  );
}
