import { createContext, useCallback, useContext, useRef, useState, type KeyboardEvent, type PointerEvent, type ReactElement, type ReactNode } from "react";
import { cssNumbers } from "./css-vars";
import { Panel, type PanelProps } from "./Panel";
import config from "./ui-config.json";
import "./window.css";

export interface Pos {
  readonly x: number;
  readonly y: number;
}

/** 窗口左上角（视口像素）夹取：左右下至少留 minVisible 像素在视口内，标题栏不出上边，拖出去也能抓回来。 */
export function clampWindow(p: Pos, size: { width: number; height: number }, view: { width: number; height: number }, minVisible: number): Pos {
  const x = Math.min(Math.max(p.x, minVisible - size.width), view.width - minVisible);
  const y = Math.min(Math.max(p.y, 0), view.height - minVisible);
  return { x, y };
}

/** 窗口叠放顺序：点到哪个，哪个到最上层。 */
const StackContext = createContext<(() => number) | null>(null);

export function WindowStack({ children }: { readonly children: ReactNode }): ReactElement {
  const top = useRef(0);
  const raise = useCallback(() => (top.current += 1), []);
  return <StackContext.Provider value={raise}>{children}</StackContext.Provider>;
}

let looseTop = 0;
const looseRaise = (): number => (looseTop += 1);

export type WindowProps = PanelProps & {
  /** 打开时的左上角（视口像素）。 */
  readonly initial: Pos;
  /** 宽度（设计单位）。 */
  readonly widthU: number;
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

// 窗口式面板（P1-C19）：按住标题栏拖动，夹在视口内；点到即置顶；关闭按钮或 Esc 关闭。内容与五种状态沿用 Panel。
export function Window(props: WindowProps): ReactElement {
  const { initial, widthU, inline = false, ...panel } = props;
  const raise = useContext(StackContext) ?? looseRaise;
  const [pos, setPos] = useState(initial);
  const [z, setZ] = useState(() => raise());
  const drag = useRef<Drag | null>(null);
  const el = useRef<HTMLElement>(null);

  const down = (e: PointerEvent<HTMLElement>): void => {
    setZ(raise());
    if (!onHeader(e.target)) return;
    drag.current = { px: e.clientX, py: e.clientY, from: pos };
    e.currentTarget.setPointerCapture?.(e.pointerId);
  };
  const move = (e: PointerEvent<HTMLElement>): void => {
    const d = drag.current;
    if (d === null) return;
    const rect = el.current?.getBoundingClientRect();
    const size = { width: rect?.width ?? 0, height: rect?.height ?? 0 };
    const next = { x: d.from.x + e.clientX - d.px, y: d.from.y + e.clientY - d.py };
    setPos(clampWindow(next, size, { width: window.innerWidth, height: window.innerHeight }, config.windowMinVisiblePx));
  };
  const up = (): void => {
    drag.current = null;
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
      style={cssNumbers({ "--win-x": pos.x, "--win-y": pos.y, "--win-z": z, "--win-w": widthU })}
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
