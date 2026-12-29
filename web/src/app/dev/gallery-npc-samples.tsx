import type { ReactNode } from "react";
import { NpcServiceType } from "../../gen/shj/v1/world_npc_pb";
import { serviceName } from "../../i18n/npc";
import { ErrorCode } from "../../gen/shj/v1/errors_pb";
import { tn } from "../../i18n/npc-menu";
import { blockCopy, NPC_SOON, npcErrorText } from "../panels/npc/npc-menu-copy";
import { NpcMenuWindow, type NpcMenuWindowProps } from "../panels/npc/NpcMenuWindow";
import { npcBustId } from "../panels/npc/npc-art";
import type { NpcRowView } from "../panels/npc/npc-menu-model";
import type { SampleState } from "./gallery-samples";

// P2-C14 样张：NPC 服务菜单五种状态。数据是写死的示例，不连服务端；服务名取 NPC 文案表的通用名。
const noop = (): void => undefined;

const combat = (): { tag: string; reason: string } => {
  const c = blockCopy(ErrorCode.WORLD_IN_COMBAT);
  return { tag: c.tag, reason: c.text };
};
const soon = (): { tag: string; reason: string } => ({ tag: NPC_SOON().tag, reason: NPC_SOON().text });

const rows = (): readonly NpcRowView[] => [
  { serviceId: "svc_wh", label: serviceName("", NpcServiceType.WAREHOUSE), state: "open", tag: "", reason: "" },
  { serviceId: "svc_shop", label: serviceName("", NpcServiceType.SHOP), state: "open", tag: "", reason: "" },
  { serviceId: "svc_bb", label: serviceName("", NpcServiceType.BUYBACK), state: "blocked", ...combat() },
  { serviceId: "svc_q", label: serviceName("", NpcServiceType.QUEST), state: "soon", ...soon() },
];

/** 样张按游戏里的实际尺寸显示：窗口式面板在 HUD 层里 1 单位 = 1 像素（tokens.css 的 hud-pc 视口）。 */
export function npcMenuSample(state: SampleState): ReactNode {
  return <div data-viewport="hud-pc">{npcMenuState(state)}</div>;
}

function npcMenuState(state: SampleState): ReactNode {
  const common: NpcMenuWindowProps = { title: tn("loc.ui.npc.sample.name"), greeting: tn("loc.ui.npc.greet"), bust: npcBustId("npc_qh_01"), phase: "ready", rows: rows(), inline: true, initial: { x: 0, y: 0 }, onClose: noop, onChoose: noop, leaveLabel: tn("loc.ui.npc.leave") };
  switch (state) {
    case "loading":
      return <NpcMenuWindow {...common} phase="loading" />;
    case "empty":
      return <NpcMenuWindow {...common} rows={[]} />;
    case "error":
      return <NpcMenuWindow {...common} phase="error" errorText={npcErrorText(ErrorCode.WORLD_NPC_OUT_OF_RANGE)} onRetry={noop} />;
    case "disabled":
      return <NpcMenuWindow {...common} rows={rows().filter((r) => r.state !== "open")} />;
    default:
      return <NpcMenuWindow {...common} />;
  }
}
