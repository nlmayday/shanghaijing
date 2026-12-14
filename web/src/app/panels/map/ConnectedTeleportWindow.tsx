// 接到资产会话的区域传送（P2-C10）：目的地视图取自服务端（TeleportStore），传送走资产命令（request_id、等待、
// 五种结果由资产会话管）。不先在本地显示成功：命令成功后关窗，换图由服务端随后的 MapTransferNotice 与快照完成。
// 失败时确认框写原因并说明未扣灵石（扣费与位置转移同一事务）。
import { useEffect, useMemo, useRef, useState, useSyncExternalStore, type ReactElement } from "react";
import { ErrorCode } from "../../../gen/shj/v1/errors_pb";
import { lookupCopy } from "../../../i18n";
import { errorCopyKey } from "../../../i18n/errors";
import { useAssetSnapshot, type AssetSession } from "../../../state/asset";
import type { AssetCommandSpec } from "../../../state/asset/command";
import { buttonStateOf, commandControl } from "../../../state/asset/control";
import { teleportSpec, type TeleportStore } from "../../../state/asset/teleport";
import type { AssetSnapshot } from "../../../state/asset/table";
import type { UiTelemetry } from "../../../telemetry/ui-events";
import type { Pos } from "../../../ui/Window";
import type { MapCommand } from "./map-model";
import { teleportRowsOf } from "./teleport-assets";
import { TeleportWindow } from "./TeleportWindow";

export interface ConnectedTeleportWindowProps {
  readonly session: AssetSession;
  readonly store: TeleportStore;
  /** 传送 NPC 的实体 ID（命令带上，服务端做距离检查）。 */
  readonly npcEntityId: bigint;
  readonly inline?: boolean;
  readonly initial: Pos;
  readonly onClose: () => void;
  /** 确认框的决定发 ui.confirm.decided（06_data/03 §9）。 */
  readonly telemetry?: UiTelemetry | undefined;
}

const errorText = (code: ErrorCode): string => lookupCopy(errorCopyKey(code));

function commandOf(snapshot: AssetSnapshot, spec: AssetCommandSpec | null): MapCommand {
  if (spec === null) return { state: "idle" };
  const control = commandControl(snapshot, spec);
  if (control.kind === "error") return { state: "error", errorText: errorText(control.code) };
  if (control.kind === "disabled") {
    const b = buttonStateOf(control);
    return { state: "error", errorText: b.state === "disabled" ? b.disabledReason : "" };
  }
  return { state: control.kind };
}

export function ConnectedTeleportWindow({ session, store, npcEntityId, inline, initial, onClose, telemetry }: ConnectedTeleportWindowProps): ReactElement {
  const snapshot = useAssetSnapshot(session);
  const state = useSyncExternalStore(store.subscribe, store.get);
  const [selected, setSelected] = useState<string | null>(null);
  const [active, setActive] = useState<AssetCommandSpec | null>(null);
  const closed = useRef(false);
  const repriced = useRef<object | null>(null);

  useEffect(() => store.request(npcEntityId), [store, npcEntityId]);

  const rows = useMemo(() => (state.view === null ? [] : teleportRowsOf(state.view)), [state.view]);
  const entry = active === null ? undefined : snapshot.commands.get(active.key);
  useEffect(() => {
    if (entry?.phase !== "success" || closed.current) return;
    closed.current = true;
    session.dismiss(entry.key);
    onClose();
  }, [entry, session, onClose]);
  // 费用变了（2182）：重新要目的地视图，确认框写原因，再确认时按新视图的费用发。
  useEffect(() => {
    if (entry === undefined || entry.phase !== "rejected" || entry.errorCode !== ErrorCode.TELEPORT_PRICE_CHANGED || repriced.current === entry) return;
    repriced.current = entry;
    store.request(npcEntityId);
  }, [entry, store, npcEntityId]);

  const onConfirm = (destinationId: string): void => {
    const row = rows.find((r) => r.destinationId === destinationId);
    if (row === undefined || row.block !== null) return;
    const spec = teleportSpec({ destinationId, cost: row.cost, currencyId: row.currencyId, npcEntityId });
    setActive(spec);
    void session.submit(spec);
  };
  const onCancelConfirm = (): void => {
    if (active !== null) session.dismiss(active.key);
    setActive(null);
    setSelected(null);
  };
  const onDecision = (decision: "confirm" | "cancel"): void => {
    const row = rows.find((r) => r.destinationId === selected);
    if (telemetry === undefined || row === undefined) return;
    telemetry.emit({
      name: "ui.confirm.decided",
      screen_id: "UI-MAP-003",
      confirm_type: "teleport",
      risk_items: "",
      cost: Number(row.cost),
      accepted: decision === "confirm",
      ...(decision === "cancel" ? { cancel_reason: "cancel" } : {}),
    });
  };
  const phase = state.view !== null ? "ready" : state.failed ? "error" : "loading";
  return (
    <TeleportWindow
      phase={phase}
      rows={rows}
      selected={selected}
      command={commandOf(snapshot, active)}
      inline={inline ?? false}
      initial={initial}
      onPick={setSelected}
      onConfirm={onConfirm}
      onCancelConfirm={onCancelConfirm}
      onDecision={onDecision}
      onRetry={() => store.request(npcEntityId)}
      onClose={onClose}
    />
  );
}
