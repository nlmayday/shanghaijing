import type { ReactNode } from "react";
import { NpcServiceType } from "../../gen/shj/v1/world_npc_pb";
import { serviceName } from "../../i18n/npc";
import { tn } from "../../i18n/npc-menu";
import { NpcMenuWindow, type NpcMenuWindowProps } from "../panels/npc/NpcMenuWindow";
import type { NpcRowView } from "../panels/npc/npc-menu-model";
import type { SampleState } from "./gallery-samples";

// P2-C14 样张：NPC 服务菜单五种状态。数据是写死的示例，不连服务端；服务名取 NPC 文案表的通用名。
const noop = (): void => undefined;

const rows = (): readonly NpcRowView[] => [
  { serviceId: "svc_wh", label: serviceName("", NpcServiceType.WAREHOUSE), state: "open", reason: "" },
  { serviceId: "svc_shop", label: serviceName("", NpcServiceType.SHOP), state: "open", reason: "" },
  { serviceId: "svc_bb", label: serviceName("", NpcServiceType.BUYBACK), state: "blocked", reason: tn("loc.ui.npc.sample.combat") },
  { serviceId: "svc_q", label: serviceName("", NpcServiceType.QUEST), state: "soon", reason: tn("loc.ui.npc.soon") },
];

export function npcMenuSample(state: SampleState): ReactNode {
  const common: NpcMenuWindowProps = { title: tn("loc.ui.npc.sample.name"), phase: "ready", rows: rows(), inline: true, initial: { x: 0, y: 0 }, onClose: noop, onChoose: noop };
  switch (state) {
    case "loading":
      return <NpcMenuWindow {...common} phase="loading" />;
    case "empty":
      return <NpcMenuWindow {...common} rows={[]} />;
    case "error":
      return <NpcMenuWindow {...common} phase="error" errorText={tn("loc.ui.npc.sample.error")} onRetry={noop} />;
    case "disabled":
      return <NpcMenuWindow {...common} rows={rows().filter((r) => r.state !== "open")} />;
    default:
      return <NpcMenuWindow {...common} />;
  }
}
