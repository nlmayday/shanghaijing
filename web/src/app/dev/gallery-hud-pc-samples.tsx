// DEC-2026-167 PC 布局（方案 C）新区块的样张：月弧资源槽、聊天框、经验条、小地图框、系统按钮，各五种状态。
// 数据是写死的示例，不连世界。
import type { ReactNode } from "react";
import { ChatBox } from "../panels/hud/ChatBox";
import type { HudChatMessage } from "../panels/hud/chat-types";
import { ExpBar } from "../panels/hud/ExpBar";
import { MapCluster } from "../panels/hud/MapCluster";
import { ResourceArc } from "../panels/hud/ResourceArc";
import { SystemButtons } from "../panels/hud/SystemButtons";
import { EMPTY_HUD_VIEW, IDLE_LINK, type HudView } from "../panels/hud/hud-types";
import { SAMPLE_MAP, SAMPLE_MAP_MARKS, SAMPLE_READY_VIEW } from "./gallery-hud-samples";
import type { SampleState } from "./gallery-samples";

const noop = (): void => undefined;

/** 月弧：加载＝无数据；空＝灵力见底；正常＝部分；错误＝断线后仍显示旧值；禁用＝倒下（灰）。 */
export function arcSample(state: SampleState): ReactNode {
  const pair = (hp: number | null, mp: number | null, dim = false): ReactNode => (
    <div className="gallery-hud-arcs">
      <div className="gallery-hud-arc">
        <ResourceArc kind="hp" side="left" value={hp} max={hp === null ? null : 120} dim={dim} />
      </div>
      <div className="gallery-hud-arc">
        <ResourceArc kind="mp" side="right" value={mp} max={mp === null ? null : 60} dim={dim} />
      </div>
    </div>
  );
  if (state === "loading") return pair(null, null);
  if (state === "empty") return pair(120, 0);
  if (state === "disabled") return pair(0, 12, true);
  // 错误（断线）时保留最后一次服务端下发的值，与正常同样显示。
  return pair(82, 36);
}

const MESSAGES: readonly HudChatMessage[] = [
  { seq: 1, channel: "combat", body: { kind: "damage_out", target: { kind: "monster", name: "", templateId: "m101" }, amount: 18 } },
  { seq: 2, channel: "combat", body: { kind: "damage_in", source: { kind: "monster", name: "", templateId: "m101" }, amount: 6 } },
  { seq: 3, channel: "combat", body: { kind: "kill", target: { kind: "monster", name: "", templateId: "m101" } } },
  { seq: 4, channel: "system", body: { kind: "cultivation", amount: 12 } },
  { seq: 5, channel: "system", body: { kind: "wallet", currencyId: "spirit_stone", delta: 5 } },
];

/** 聊天框：加载、空、正常（综合页）、错误（断线）、禁用（附近频道未开放）；输入框始终禁用。 */
export function chatSample(state: SampleState): ReactNode {
  let body: ReactNode;
  if (state === "loading") body = <ChatBox phase="loading" messages={[]} />;
  else if (state === "empty") body = <ChatBox phase="ready" messages={[]} />;
  else if (state === "error") body = <ChatBox phase="error" messages={MESSAGES} />;
  else if (state === "disabled") body = <ChatBox phase="ready" messages={MESSAGES} initialTab="nearby" />;
  else body = <ChatBox phase="ready" messages={MESSAGES} />;
  return <div className="gallery-hud-chat">{body}</div>;
}

/** 经验条：加载、空（服务端没给修为，显示“—”）、正常、错误、禁用（修为已满待突破）。 */
export function expSample(state: SampleState): ReactNode {
  let body: ReactNode;
  if (state === "loading") body = <ExpBar phase="loading" exp={null} />;
  else if (state === "empty") body = <ExpBar phase="ready" exp={null} />;
  else if (state === "error") body = <ExpBar phase="error" exp={null} />;
  // 禁用态即“修为已满、需突破”（P2-B09c）：再得修为会被截掉，条上一直显示“已满”。
  else if (state === "disabled") body = <ExpBar phase="ready" exp={{ current: 1000, required: 1000, full: true }} />;
  else body = <ExpBar phase="ready" exp={{ current: 376, required: 1000, full: false }} />;
  return <div className="gallery-hud-exp">{body}</div>;
}

const MAP_VIEW: HudView = { ...SAMPLE_READY_VIEW, link: { ...IDLE_LINK, rttMs: 36 } };

function mapViewFor(state: SampleState): HudView {
  if (state === "loading") return EMPTY_HUD_VIEW;
  if (state === "empty") return { ...MAP_VIEW, dots: [] };
  if (state === "error") return { ...MAP_VIEW, net: "down", link: IDLE_LINK };
  if (state === "disabled") return { ...MAP_VIEW, net: "weak", link: { ...IDLE_LINK, rttMs: 420 } };
  return MAP_VIEW;
}

/** 小地图框：地图名、坐标、线路、延迟与地图按钮；禁用态不给地图窗口回调（世界地图按钮置灰）。 */
export function mapFrameSample(state: SampleState): ReactNode {
  const open = state === "disabled" ? {} : { onOpenMap: noop, onRecall: noop };
  return (
    <div className="gallery-screen gallery-screen--hud gallery-screen--hud-top">
      <div className="hud" data-viewport="hud-pc">
        <MapCluster view={mapViewFor(state)} map={SAMPLE_MAP} marks={state === "ready" ? SAMPLE_MAP_MARKS : []} show={{ minimap: true, net: true, recall: true }} {...open} />
      </div>
    </div>
  );
}

/** 系统按钮：加载（都不可点）、空（都没开放）、正常（设置可用）、错误（断线时设置仍可用）、禁用（都置灰）。 */
export function systemSample(state: SampleState): ReactNode {
  const handlers = state === "ready" || state === "error" ? { settings: noop } : {};
  return (
    <div className="gallery-screen gallery-screen--hud gallery-screen--hud-bottom">
      <div className="hud" data-viewport="hud-pc">
        <SystemButtons phase={state === "loading" ? "loading" : state === "error" ? "error" : "ready"} handlers={handlers} />
      </div>
    </div>
  );
}
