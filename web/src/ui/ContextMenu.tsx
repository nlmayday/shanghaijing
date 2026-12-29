import { useEffect, useLayoutEffect, useRef, useState, type KeyboardEvent, type ReactElement } from "react";
import { createPortal } from "react-dom";
import { cssNumbers } from "./css-vars";
import "./context-menu.css";

export interface ContextMenuItem {
  readonly id: string;
  readonly label: string;
  /** 给了原因就是禁用：原因画在菜单项下面，不能只放悬停提示。 */
  readonly disabledReason?: string;
  readonly danger?: boolean;
}

export interface ContextMenuProps {
  /** 菜单的可访问名称（已过文案表）。 */
  readonly label: string;
  /** 打开位置（视口像素，一般是右键坐标）；放不下时贴边。 */
  readonly x: number;
  readonly y: number;
  readonly items: readonly ContextMenuItem[];
  readonly onSelect: (id: string) => void;
  readonly onClose: () => void;
  /** 样张页里就地显示（不用视口坐标）。 */
  readonly inline?: boolean;
}

const enabled = (i: ContextMenuItem): boolean => i.disabledReason === undefined;

/** 菜单左上角（视口像素）：默认在指针处，右、下放不下时向左、向上翻，不出视口。 */
export function placeMenu(at: { x: number; y: number }, size: { width: number; height: number }, view: { width: number; height: number }): { left: number; top: number } {
  const left = at.x + size.width <= view.width ? at.x : Math.max(0, at.x - size.width);
  const top = at.y + size.height <= view.height ? at.y : Math.max(0, view.height - size.height);
  return { left, top };
}

// 右键菜单：打开时焦点落在第一个可用项；方向键移动，回车或点击选中；Esc、点菜单外、再次右键关闭。
export function ContextMenu({ label, x, y, items, onSelect, onClose, inline = false }: ContextMenuProps): ReactElement {
  const root = useRef<HTMLDivElement>(null);
  const [place, setPlace] = useState<{ left: number; top: number }>({ left: x, top: y });

  useLayoutEffect(() => {
    if (inline || root.current === null) return;
    const r = root.current.getBoundingClientRect();
    setPlace(placeMenu({ x, y }, { width: r.width, height: r.height }, { width: window.innerWidth, height: window.innerHeight }));
  }, [x, y, inline, items.length]);

  useEffect(() => {
    const buttons = root.current?.querySelectorAll<HTMLElement>("[role='menuitem']:not([aria-disabled='true'])");
    buttons?.[0]?.focus();
  }, []);

  useEffect(() => {
    const away = (): void => onClose();
    // 打开菜单的那次右键还在冒泡：晚一拍再监听，免得它把刚开的菜单关掉。
    const arm = window.setTimeout(() => {
      document.addEventListener("pointerdown", away);
      document.addEventListener("contextmenu", away);
    }, 0);
    return () => {
      window.clearTimeout(arm);
      document.removeEventListener("pointerdown", away);
      document.removeEventListener("contextmenu", away);
    };
  }, [onClose]);

  const onKeyDown = (e: KeyboardEvent<HTMLDivElement>): void => {
    if (e.key === "Escape") return onClose();
    if (e.key !== "ArrowDown" && e.key !== "ArrowUp") return;
    e.preventDefault();
    const list = [...(root.current?.querySelectorAll<HTMLElement>("[role='menuitem']:not([aria-disabled='true'])") ?? [])];
    if (list.length === 0) return;
    const at = list.indexOf(document.activeElement as HTMLElement);
    const next = e.key === "ArrowDown" ? (at + 1) % list.length : (at - 1 + list.length) % list.length;
    list[next]?.focus();
  };

  const style = inline ? undefined : cssNumbers({ "--menu-x": place.left, "--menu-y": place.top });
  const menu = (
    // 菜单自己的点击不能被“点菜单外关闭”当成菜单外：pointerdown 在 document 上监听，这里先拦住。
    <div
      ref={root}
      className={inline ? "ui-menu ui-menu--inline" : "ui-menu"}
      data-viewport={inline ? undefined : "hud-pc"}
      role="menu"
      aria-label={label}
      style={style}
      onKeyDown={onKeyDown}
      onPointerDown={(e) => e.nativeEvent.stopImmediatePropagation()}
      onContextMenu={(e) => {
        e.preventDefault();
        e.nativeEvent.stopImmediatePropagation();
      }}
    >
      {items.map((i) => (
        <button
          key={i.id}
          type="button"
          role="menuitem"
          className="ui-menu__item"
          data-danger={i.danger === true ? true : undefined}
          aria-disabled={enabled(i) ? undefined : true}
          onClick={() => {
            if (enabled(i)) onSelect(i.id);
          }}
        >
          <span className="ui-menu__label">{i.label}</span>
          {i.disabledReason === undefined ? null : <span className="ui-menu__reason">{i.disabledReason}</span>}
        </button>
      ))}
    </div>
  );
  // 挂到页面顶层（巡检 2026-12-29）：窗口面板的 backdrop-filter 与窗口缩放会让按视口坐标放的菜单偏位；样张页就地画。
  return inline ? menu : createPortal(menu, document.body);
}
