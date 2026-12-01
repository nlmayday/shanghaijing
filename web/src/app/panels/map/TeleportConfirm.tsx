// 传送确认（P2-C10，UI-MAP-003；04_ux/02 §4.6；02_requirements/24 §6；02_requirements/15 §11）。
// 入口有三处：营地区域传送 NPC、山海城驿站传送台、世界地图上已激活的界碑；这里只是确认框本身。
// 目的地、费用、风险、禁止状态都读服务端视图，费用数字不在客户端按倍率重算；失败时写明未扣除灵石（扣费与位置转移同一事务）。
// 决定交调用方发 `ui.confirm.decided`；传送命令（request_id、等待、查询、五种结果）在地图合同落地后接入。
import type { ReactElement } from "react";
import { mapText, tm } from "../../../i18n/map";
import { ConfirmDialog } from "../../../ui";
import { MAP_SCREEN, teleportBlockOf, type MapCommand, type TeleportBlock, type TeleportOffer } from "./map-model";

export type ConfirmDecision = "confirm" | "cancel";

export interface TeleportConfirmProps {
  readonly offer: TeleportOffer;
  /** 角色当前的禁止状态（战斗、红名等），服务端给出；没有为空。 */
  readonly block: TeleportBlock | null;
  readonly command: MapCommand;
  readonly inline: boolean;
  /** 确认框的决定，调用方据此发 `ui.confirm.decided`。 */
  readonly onDecision: (decision: ConfirmDecision) => void;
  readonly onConfirm: (campId: string, requestId: string) => void;
  readonly onCancel: () => void;
}

type DialogState =
  | { readonly state: "idle" | "pending" | "querying" | "success" }
  | { readonly state: "error"; readonly errorText: string }
  | { readonly state: "disabled"; readonly disabledReason: string };

/** 失败优先（写明未扣灵石），其次禁止状态（确认禁用并说明），否则跟命令状态走。 */
function dialogState(block: TeleportBlock | null, command: MapCommand): DialogState {
  if (command.state === "error") return { state: "error", errorText: tm("loc.ui.map.teleport.failed", { reason: command.errorText }) };
  if (block !== null && command.state === "idle") return { state: "disabled", disabledReason: tm(`loc.ui.map.teleport.block.${block}`) };
  return { state: command.state };
}

export function TeleportConfirm(props: TeleportConfirmProps): ReactElement {
  const { offer } = props;
  const name = mapText(offer.destNameKey);
  const block = teleportBlockOf(offer, props.block);
  const st = dialogState(block, props.command);
  const common = {
    title: tm("loc.ui.map.teleport.title"),
    facts: { object: name, cost: tm("loc.ui.map.teleport.cost", { amount: offer.costLingshi }), result: tm("loc.ui.map.teleport.result", { name }) },
    confirmLabel: tm("loc.ui.map.teleport.ok"),
    inline: props.inline,
    onConfirm: (requestId: string) => {
      props.onDecision("confirm");
      props.onConfirm(offer.campId, requestId);
    },
    onCancel: () => {
      props.onDecision("cancel");
      props.onCancel();
    },
  } as const;
  const body = (
    <p className="map-teleport__risk" data-risk={offer.risk}>
      {tm("loc.ui.map.teleport.risk", { risk: tm(`loc.ui.map.risk.${offer.risk}`) })}
    </p>
  );
  return (
    <div className="map-teleport" data-screen={MAP_SCREEN.teleport}>
      {st.state === "error" ? (
        <ConfirmDialog {...common} state="error" errorText={st.errorText}>
          {body}
        </ConfirmDialog>
      ) : st.state === "disabled" ? (
        <ConfirmDialog {...common} state="disabled" disabledReason={st.disabledReason}>
          {body}
        </ConfirmDialog>
      ) : (
        <ConfirmDialog {...common} state={st.state}>
          {body}
        </ConfirmDialog>
      )}
    </div>
  );
}
