// 区域传送（P2-C10，UI-MAP-003 的入口；24 §6）：传送 NPC（营地驿卒、山海城驿站传送台）打开的目的地列表，
// 点能传的一行出传送确认框；block_reason 不是 NONE 的行点了不出确认框，只在这一行里写原因（总指挥 2026-12-27）。
// 名称、费用、风险、禁止状态都原样取服务端视图；未发现、未开放与原因不明的目的地不显示费用（服务端照样下发 cost，界面不显示）。
// 列表与确认框都只显示，传送命令与目的地视图由 ConnectedTeleportWindow 接到资产会话。
import type { ReactElement } from "react";
import { mapText, tm } from "../../../i18n/map";
import { Window, type Pos } from "../../../ui/Window";
import { WINDOW_SIZE } from "../window-layout";
import { MAP_SCREEN, type MapCommand, type TeleportBlock } from "./map-model";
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

/** 不显示价格的禁止原因：长期挡住的；战斗中这类临时原因照旧显示价格。 */
const COSTLESS_BLOCKS: ReadonlySet<TeleportBlock> = new Set([
  "undiscovered",
  "not_open",
  "unavailable",
]);

function RowStatus({ row }: { readonly row: TeleportRow }): ReactElement {
  if (row.block === "undiscovered")
    return (
      <span className="map-tp__note">
        {tm("loc.ui.map.teleport.row_undiscovered")}
      </span>
    );
  if (row.block !== null && COSTLESS_BLOCKS.has(row.block))
    return (
      <span className="map-tp__note map-tp__note--blocked">
        {tm("loc.ui.map.teleport.row_blocked")}
      </span>
    );
  const cost = (
    <span className="map-tp__cost">
      {tm("loc.ui.map.teleport.cost", { amount: row.offer.costLingshi })}
    </span>
  );
  if (row.block === null) return cost;
  return (
    <>
      {cost}
      <span className="map-tp__note map-tp__note--blocked">
        {tm("loc.ui.map.teleport.row_blocked")}
      </span>
    </>
  );
}

interface ListProps {
  readonly rows: readonly TeleportRow[];
  readonly selected: string | null;
  readonly onPick: (id: string) => void;
}

function List({ rows, selected, onPick }: ListProps): ReactElement {
  return (
    <ul className="map-tp" data-screen={MAP_SCREEN.teleport}>
      {rows.map((row) => {
        const reasonId = `map-tp-reason-${row.destinationId}`;
        const explain = row.block !== null && row.destinationId === selected;
        return (
          <li key={row.destinationId}>
            <button
              type="button"
              className="map-tp__row"
              data-testid="teleport-row"
              data-dest={row.destinationId}
              data-risk={row.offer.risk}
              data-blocked={row.block !== null}
              aria-describedby={explain ? reasonId : undefined}
              onClick={() => onPick(row.destinationId)}
            >
              <span className="map-tp__name">
                {mapText(row.offer.destNameKey)}
              </span>
              <span className="map-risk" data-risk={row.offer.risk}>
                {tm(`loc.ui.map.risk.${row.offer.risk}`)}
              </span>
              <span className="map-tp__status">
                <RowStatus row={row} />
              </span>
            </button>
            {explain && row.block !== null ? (
              <p
                id={reasonId}
                className="map-tp__reason"
                role="status"
                data-testid="teleport-blocked-reason"
              >
                {tm(`loc.ui.map.teleport.block.${row.block}`)}
              </p>
            ) : null}
          </li>
        );
      })}
    </ul>
  );
}

export function TeleportWindow(props: TeleportWindowProps): ReactElement {
  const common = {
    title: tm("loc.ui.map.teleport.window_title"),
    initial: props.initial,
    widthU: SIZE.w,
    maxHeightU: SIZE.h,
    inline: props.inline ?? false,
    onClose: props.onClose,
  } as const;
  if (props.phase === "loading") return <Window {...common} view="loading" />;
  if (props.phase === "error")
    return (
      <Window
        {...common}
        view="error"
        errorText={tm("loc.ui.map.teleport.load_failed")}
        {...(props.onRetry === undefined ? {} : { onRetry: props.onRetry })}
      />
    );
  if (props.rows.length === 0)
    return (
      <Window
        {...common}
        view="empty"
        emptyText={tm("loc.ui.map.teleport.empty")}
      />
    );
  // 确认框只给能传的目的地（block_reason 为 NONE）；被挡住的行原因写在行里。
  const picked = props.rows.find(
    (r) => r.destinationId === props.selected && r.block === null,
  );
  return (
    <Window {...common} view="ready">
      <List rows={props.rows} selected={props.selected} onPick={props.onPick} />
      {picked === undefined ? null : (
        <TeleportConfirm
          offer={picked.offer}
          block={picked.block}
          command={props.command}
          inline={props.inline ?? false}
          onDecision={props.onDecision}
          onConfirm={(_, requestId) =>
            props.onConfirm(picked.destinationId, requestId)
          }
          onCancel={props.onCancelConfirm}
        />
      )}
    </Window>
  );
}
