// 区域传送（P2-C10，UI-MAP-003 的入口；24 §6）：传送 NPC（营地驿卒、山海城驿站传送台）打开的目的地列表，
// 点一行出传送确认框。名称、费用、风险、禁止状态都原样取服务端视图；未发现的目的地不显示费用。
// 列表与确认框都只显示，传送命令与目的地视图由 ConnectedTeleportWindow 接到资产会话。
import type { ReactElement } from "react";
import { mapText, tm } from "../../../i18n/map";
import { Window, type Pos } from "../../../ui/Window";
import { WINDOW_SIZE } from "../window-layout";
import { MAP_SCREEN, type MapCommand } from "./map-model";
import type { TeleportRow } from "./teleport-assets";
import { TeleportConfirm, type ConfirmDecision } from "./TeleportConfirm";
import "./map.css";

export interface TeleportWindowProps {
  readonly phase: "loading" | "ready" | "error";
  readonly rows: readonly TeleportRow[];
  /** 打开确认框的目的地；没有为 null。 */
  readonly selected: string | null;
  readonly command: MapCommand;
  readonly inline?: boolean;
  readonly initial: Pos;
  readonly onPick: (destinationId: string) => void;
  readonly onConfirm: (destinationId: string, requestId: string) => void;
  readonly onCancelConfirm: () => void;
  readonly onDecision: (decision: ConfirmDecision) => void;
  readonly onRetry?: () => void;
  readonly onClose: () => void;
}

const SIZE = WINDOW_SIZE.teleport;

function RowStatus({ row }: { readonly row: TeleportRow }): ReactElement {
  if (row.block === "undiscovered") return <span className="map-tp__note">{tm("loc.ui.map.teleport.row_undiscovered")}</span>;
  const cost = <span className="map-tp__cost">{tm("loc.ui.map.teleport.cost", { amount: row.offer.costLingshi })}</span>;
  if (row.block === null) return cost;
  return (
    <>
      {cost}
      <span className="map-tp__note map-tp__note--blocked">{tm("loc.ui.map.teleport.row_blocked")}</span>
    </>
  );
}

function List({ rows, onPick }: { readonly rows: readonly TeleportRow[]; readonly onPick: (id: string) => void }): ReactElement {
  return (
    <ul className="map-tp" data-screen={MAP_SCREEN.teleport}>
      {rows.map((row) => (
        <li key={row.destinationId}>
          <button type="button" className="map-tp__row" data-testid="teleport-row" data-dest={row.destinationId} data-risk={row.offer.risk} data-blocked={row.block !== null} onClick={() => onPick(row.destinationId)}>
            <span className="map-tp__name">{mapText(row.offer.destNameKey)}</span>
            <span className="map-risk" data-risk={row.offer.risk}>
              {tm(`loc.ui.map.risk.${row.offer.risk}`)}
            </span>
            <span className="map-tp__status">
              <RowStatus row={row} />
            </span>
          </button>
        </li>
      ))}
    </ul>
  );
}

export function TeleportWindow(props: TeleportWindowProps): ReactElement {
  const common = { title: tm("loc.ui.map.teleport.window_title"), initial: props.initial, widthU: SIZE.w, maxHeightU: SIZE.h, inline: props.inline ?? false, onClose: props.onClose } as const;
  if (props.phase === "loading") return <Window {...common} view="loading" />;
  if (props.phase === "error") return <Window {...common} view="error" errorText={tm("loc.ui.map.teleport.load_failed")} {...(props.onRetry === undefined ? {} : { onRetry: props.onRetry })} />;
  if (props.rows.length === 0) return <Window {...common} view="empty" emptyText={tm("loc.ui.map.teleport.empty")} />;
  const picked = props.rows.find((r) => r.destinationId === props.selected);
  return (
    <Window {...common} view="ready">
      <List rows={props.rows} onPick={props.onPick} />
      {picked === undefined ? null : (
        <TeleportConfirm
          offer={picked.offer}
          block={picked.block}
          command={props.command}
          inline={props.inline ?? false}
          onDecision={props.onDecision}
          onConfirm={(_, requestId) => props.onConfirm(picked.destinationId, requestId)}
          onCancel={props.onCancelConfirm}
        />
      )}
    </Window>
  );
}
