import { useRef, useState, type PointerEvent as ReactPointerEvent, type ReactElement } from "react";
import { th } from "../../../i18n/hud";
import { Tabs, type TabDef } from "../../../ui/Tabs";
import { TextField } from "../../../ui/TextField";
import config from "./hud-config.json";
import { chatText } from "./chat-copy";
import { resizeChat, type ChatEdge, type ChatSize } from "./chat-size";
import type { HudChatMessage } from "./chat-types";
import type { HudPhase } from "./hud-types";
import "./chat.css";

type ChatTab = "all" | "combat" | "nearby" | "system";

export interface ChatBoxProps {
  readonly phase: HudPhase;
  readonly messages: readonly HudChatMessage[];
  /** 显示条数上限；不给时取 hud-config.json 的 chatMaxMessages。 */
  readonly maxMessages?: number;
  /** 初始折叠（样张用）。 */
  readonly initialCollapsed?: boolean;
  /** 初始标签（样张用）。 */
  readonly initialTab?: ChatTab;
  /** 当前尺寸；给了才出拖动把手（窗口规格 9）。 */
  readonly size?: ChatSize;
  /** 拖动中报新尺寸（已夹在合法范围内）。 */
  readonly onResize?: (size: ChatSize) => void;
  /** 松手时报最终尺寸，调用方存本地。 */
  readonly onResizeEnd?: (size: ChatSize) => void;
  /** 算范围用的视口；不给时取浏览器窗口。 */
  readonly viewport?: { readonly width: number; readonly height: number };
}

const EDGES: readonly ChatEdge[] = ["corner", "top", "right"];

interface Drag {
  readonly edge: ChatEdge;
  readonly x: number;
  readonly y: number;
  readonly start: ChatSize;
  last: ChatSize;
}

/** 三个拖动把手：按下记起点与起始尺寸，移动按位移算新尺寸，松手报最终尺寸。 */
function ResizeHandles({ size, onResize, onResizeEnd, viewport }: { readonly size: ChatSize; readonly onResize: (s: ChatSize) => void; readonly onResizeEnd: ((s: ChatSize) => void) | undefined; readonly viewport: ChatBoxProps["viewport"] }): ReactElement {
  const drag = useRef<Drag | null>(null);
  const view = (): { width: number; height: number } => viewport ?? { width: window.innerWidth, height: window.innerHeight };
  const down = (edge: ChatEdge) => (e: ReactPointerEvent<HTMLSpanElement>): void => {
    if (e.button !== 0) return;
    e.preventDefault();
    e.currentTarget.setPointerCapture?.(e.pointerId);
    drag.current = { edge, x: e.clientX, y: e.clientY, start: size, last: size };
  };
  const move = (e: ReactPointerEvent<HTMLSpanElement>): void => {
    const d = drag.current;
    if (d === null) return;
    d.last = resizeChat(d.start, d.edge, { dx: e.clientX - d.x, dy: e.clientY - d.y }, view());
    onResize(d.last);
  };
  const up = (): void => {
    const d = drag.current;
    drag.current = null;
    if (d !== null) onResizeEnd?.(d.last);
  };
  return (
    <>
      {EDGES.map((edge) => (
        <span key={edge} className="hud-chat__resize" data-edge={edge} data-testid={`hud-chat-resize-${edge}`} aria-hidden="true" onPointerDown={down(edge)} onPointerMove={move} onPointerUp={up} onPointerCancel={up} />
      ))}
    </>
  );
}

const TABS: readonly ChatTab[] = ["all", "combat", "nearby", "system"];

function shownOf(tab: ChatTab, messages: readonly HudChatMessage[], max: number): readonly HudChatMessage[] {
  if (tab === "nearby") return [];
  // 综合页不收战斗消息（总指挥 2026-12-14：伤害刷屏会把拾取、系统消息挤掉），战斗消息只在战斗页。
  const list = tab === "all" ? messages.filter((m) => m.channel !== "combat") : messages.filter((m) => m.channel === tab);
  return list.slice(-max);
}

function Body({ phase, tab, shown }: { readonly phase: HudPhase; readonly tab: ChatTab; readonly shown: readonly HudChatMessage[] }): ReactElement {
  if (phase === "loading") {
    return (
      <p className="hud-chat__note" role="status">
        {th("loc.ui.hud.chat.loading")}
      </p>
    );
  }
  if (phase === "error") {
    return (
      <p className="hud-chat__note hud-chat__note--error" role="alert">
        {th("loc.ui.hud.chat.error")}
      </p>
    );
  }
  if (shown.length === 0) return <p className="hud-chat__note">{th(tab === "nearby" ? "loc.ui.hud.chat.empty_nearby" : "loc.ui.hud.chat.empty")}</p>;
  return (
    <ul className="hud-chat__list" data-testid="hud-chat-list">
      {shown.map((m) => (
        <li key={m.seq} className="hud-chat__msg" data-channel={m.channel}>
          {chatText(m.body)}
        </li>
      ))}
    </ul>
  );
}

// 左下聊天框（DEC-2026-167）：综合、附近、系统三个标签，消息区，底部输入框；可折叠到只剩标签条。
// 本阶段没有聊天协议：消息是本地由服务端事件生成的系统与战斗消息，输入框禁用并说明“聊天即将开放”。
export function ChatBox({ phase, messages, maxMessages = config.chatMaxMessages, initialCollapsed = false, initialTab = "all", size, onResize, onResizeEnd, viewport }: ChatBoxProps): ReactElement {
  const [tab, setTab] = useState<ChatTab>(initialTab);
  const [collapsed, setCollapsed] = useState(initialCollapsed);
  const tabs: readonly TabDef[] = TABS.map((id) => ({ id, label: th(`loc.ui.hud.chat.tab.${id}`) }));
  const toggle = (
    <button type="button" className="hud-chat__toggle" data-collapsed={collapsed} aria-label={th(collapsed ? "loc.ui.hud.chat.expand" : "loc.ui.hud.chat.collapse")} onClick={() => setCollapsed((c) => !c)}>
      <span className="hud-chat__chevron" aria-hidden="true" />
    </button>
  );
  return (
    <section className="hud-chat" data-testid="hud-chat" data-collapsed={collapsed} data-phase={phase} aria-label={th("loc.ui.hud.chat.label")}>
      <Tabs view="ready" tabs={tabs} activeId={tab} onChange={(id) => setTab(TABS.find((x) => x === id) ?? "all")} barExtra={toggle}>
        {collapsed ? null : (
          <div className="hud-chat__body">
            <Body phase={phase} tab={tab} shown={shownOf(tab, messages, maxMessages)} />
            <TextField label={th("loc.ui.hud.chat.input")} value="" onChange={() => undefined} hint={th("loc.ui.hud.chat.input_disabled")} view="disabled" disabledReason={th("loc.ui.hud.chat.input_disabled")} />
          </div>
        )}
      </Tabs>
      {collapsed || size === undefined || onResize === undefined ? null : <ResizeHandles size={size} onResize={onResize} onResizeEnd={onResizeEnd} viewport={viewport} />}
    </section>
  );
}
