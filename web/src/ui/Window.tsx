import { createContext, useContext, useEffect, useRef, useState, useSyncExternalStore, type KeyboardEvent, type PointerEvent, type ReactElement, type ReactNode } from "react";
import { cssNumbers } from "./css-vars";
import { Panel, type PanelProps } from "./Panel";
import { windowScale } from "./window-scale";
import config from "./ui-config.json";
import "./window.css";

export interface Pos {
  readonly x: number;
  readonly y: number;
}

/**
 * 窗口左上角（视口像素）夹取：标题栏整条留在视口内——左右不出边（窗口比视口宽时贴左边），
 * 不出上边，下边至少留 minVisible（标题栏高度）像素。
 */
export function clampWindow(p: Pos, size: { width: number; height: number }, view: { width: number; height: number }, minVisible: number): Pos {
  const x = Math.max(0, Math.min(p.x, view.width - size.width));
  const y = Math.min(Math.max(p.y, 0), view.height - minVisible);
  return { x, y };
}

/** 窗口叠放顺序：点到哪个，哪个到最上层；最上层那扇是焦点窗口（边框加辉光，WINDOW_SPEC 第 12 节）。 */
interface Stack {
  readonly raise: () => number;
  readonly top: () => number;
  readonly subscribe: (listener: () => void) => () => void;
}

function createStack(): Stack {
  let top = 0;
  const listeners = new Set<() => void>();
  return {
    raise: () => {
      top += 1;
      for (const l of listeners) l();
      return top;
    },
    top: () => top,
    subscribe: (listener) => {
      listeners.add(listener);
      return () => listeners.delete(listener);
    },
  };
}

const StackContext = /* @__PURE__ */ createContext<Stack | null>(null);

export function WindowStack({ children }: { readonly children: ReactNode }): ReactElement {
  const [stack] = useState(createStack);
  return <StackContext.Provider value={stack}>{children}</StackContext.Provider>;
}

const looseStack = /* @__PURE__ */ createStack();

export type WindowProps = PanelProps & {
  /** 打开时的左上角（视口像素）。 */
  readonly initial: Pos;
  /** 给了就记住拖动后的位置（本次登录内），关掉再打开落在上次的位置；不给按 initial。 */
  readonly memoryKey?: string;
  /** 宽度（设计单位）。 */
  readonly widthU: number;
  /** 定高（设计单位）：给了就固定窗口高度，正文超出在里面滚动（默认落点按这个高度避开 HUD）。 */
  readonly heightU?: number;
  /** 按内容自适应高度（设计单位）：不定高，高度在最小与最大之间随内容变，超出最大在正文里滚动。与 heightU 二选一。 */
  readonly minHeightU?: number;
  readonly maxHeightU?: number;
  /** 就地排版（样张页预览用）：不固定定位，仍可点到置顶与关闭。 */
  readonly inline?: boolean;
};

interface Drag {
  readonly px: number;
  readonly py: number;
  readonly from: Pos;
}

const onHeader = (target: EventTarget): boolean =>
  target instanceof Element && target.closest(".ui-panel__header") !== null && target.closest("button") === null;

/** 拖动过的窗口位置（按 memoryKey，本次页面会话内有效）。 */
const remembered = new Map<string, Pos>();

/**
 * 窗口布局变了（窗口出现、关掉、拖动结束、因视口变小收回）：在 window 上发这个事件，
 * 要躲开窗口的界面（教学提示条）据此重算，不用定时轮询（总指挥 2026-12-26）。
 */
export const WINDOW_LAYOUT_EVENT = "shj:window-layout";
const announceLayout = (): void => {
  window.dispatchEvent(new Event(WINDOW_LAYOUT_EVENT));
};

/** 某扇记住位置的窗口上次拖到的位置；没拖过为 undefined。停靠在它旁边的窗口据此对齐（窗口规格 7）。 */
export function rememberedPosition(memoryKey: string): Pos | undefined {
  return remembered.get(memoryKey);
}

// 窗口式面板（P1-C19）：按住标题栏拖动，夹在视口内；点到即置顶；关闭按钮或 Esc 关闭。内容与五种状态沿用 Panel。
export function Window(props: WindowProps): ReactElement {
  const { initial, memoryKey, widthU, heightU, minHeightU, maxHeightU, inline = false, ...panel } = props;
  const fit = heightU === undefined && maxHeightU !== undefined;
  const sizeVars = {
    ...(heightU === undefined ? {} : { "--win-h": heightU }),
    ...(fit ? { "--win-min-h": minHeightU ?? 0, "--win-max-h": maxHeightU } : {}),
  };
  const stack = useContext(StackContext) ?? looseStack;
  const raise = stack.raise;
  const [pos, setPos] = useState(() => (memoryKey === undefined ? undefined : remembered.get(memoryKey)) ?? initial);
  const [z, setZ] = useState(() => raise());
  // 整体缩放（巡检 2026-12-29）：按视口宽度，浏览器窗口尺寸变化时跟着变；就地排版不缩。
  const [scale, setScale] = useState(() => (inline ? 1 : windowScale({ width: window.innerWidth })));
  const top = useSyncExternalStore(stack.subscribe, stack.top, stack.top);
  const drag = useRef<Drag | null>(null);
  const el = useRef<HTMLElement>(null);
  // 玩家拖过（或取了记住的位置）就不再跟默认落点走；没拖过时调用方按新视口重算的落点直接采用（总指挥 2026-12-28）。
  const placed = useRef(memoryKey !== undefined && remembered.has(memoryKey));
  // 依赖只取坐标值：调用方每次渲染都给新对象。
  const { x: initialX, y: initialY } = initial;
  useEffect(() => {
    if (inline || placed.current) return;
    setPos((p) => (p.x === initialX && p.y === initialY ? p : { x: initialX, y: initialY }));
  }, [inline, initialX, initialY]);

  const sizeNow = (): { width: number; height: number } => {
    const rect = el.current?.getBoundingClientRect();
    return { width: rect?.width ?? 0, height: rect?.height ?? 0 };
  };
  const viewNow = (): { width: number; height: number } => ({ width: window.innerWidth, height: window.innerHeight });

  useEffect(() => {
    if (inline) return undefined;
    announceLayout();
    return announceLayout;
  }, [inline]);

  // 浏览器窗口尺寸变化：超出视口的收回视口内，没超出的保持原位（总指挥 2026-12-02）。
  useEffect(() => {
    if (inline) return undefined;
    const onResize = (): void => {
      setScale(windowScale({ width: window.innerWidth }));
      setPos((p) => {
        const next = clampWindow(p, sizeNow(), viewNow(), config.windowMinVisiblePx);
        return next.x === p.x && next.y === p.y ? p : next;
      });
    };
    window.addEventListener("resize", onResize);
    return () => window.removeEventListener("resize", onResize);
  }, [inline]);

  const down = (e: PointerEvent<HTMLElement>): void => {
    setZ(raise());
    if (!onHeader(e.target)) return;
    drag.current = { px: e.clientX, py: e.clientY, from: pos };
    e.currentTarget.setPointerCapture?.(e.pointerId);
  };
  const move = (e: PointerEvent<HTMLElement>): void => {
    const d = drag.current;
    if (d === null) return;
    const next = { x: d.from.x + e.clientX - d.px, y: d.from.y + e.clientY - d.py };
    setPos(clampWindow(next, sizeNow(), viewNow(), config.windowMinVisiblePx));
  };
  const up = (): void => {
    const dragged = drag.current !== null;
    if (dragged) placed.current = true;
    if (dragged && memoryKey !== undefined) remembered.set(memoryKey, pos);
    drag.current = null;
    if (dragged) announceLayout();
  };
  const key = (e: KeyboardEvent<HTMLElement>): void => {
    if (e.key === "Escape" && props.onClose) props.onClose();
  };

  return (
    <section
      ref={el}
      className={inline ? "ui-window ui-window--inline" : "ui-window"}
      role="dialog"
      aria-label={props.title}
      data-x={pos.x}
      data-y={pos.y}
      data-z={z}
      data-focused={z === top ? true : undefined}
      data-fixed-height={heightU === undefined ? undefined : true}
      data-fit-height={fit ? true : undefined}
      style={cssNumbers({ "--win-x": pos.x, "--win-y": pos.y, "--win-z": z, "--win-w": widthU, "--win-scale": scale, ...sizeVars })}
      onPointerDown={down}
      onPointerMove={move}
      onPointerUp={up}
      onPointerCancel={up}
      onKeyDown={key}
    >
      <Panel {...panel} />
    </section>
  );
}
