// NPC 服务菜单窗口（P2-C14）：点 NPC 后列出它的服务。可用的是按钮，被挡的与客户端还接不上的禁用并写原因。
// 只显示传进来的服务端菜单整理结果（npc-menu-model.ts），不判距离与状态。五种状态：加载、空、正常、错误、禁用。
import type { ReactElement } from "react";
import { tn } from "../../../i18n/npc-menu";
import { Button, Window, type WindowProps } from "../../../ui";
import { WINDOW_SIZE } from "../window-layout";
import type { NpcRowView } from "./npc-menu-model";
import "./npc.css";

const SIZE = WINDOW_SIZE.npc;
/** 按内容定高的最小高度（设计单位）。 */
const MIN_HEIGHT_U = 160;

export interface NpcMenuWindowProps {
  /** NPC 名（标题）。 */
  readonly title: string;
  readonly phase: "loading" | "ready" | "error";
  readonly rows: readonly NpcRowView[];
  readonly errorText?: string;
  readonly onRetry?: () => void;
  readonly onChoose: (serviceId: string) => void;
  readonly initial: WindowProps["initial"];
  readonly inline?: boolean;
  readonly onClose: () => void;
}

/** 全部不可用时的总原因：只写一条，被挡的（战斗中、读条等）优先于“即将开放”。 */
const disabledReasonOf = (rows: readonly NpcRowView[]): string => (rows.find((r) => r.state === "blocked") ?? rows[0])?.reason ?? "";

export function NpcMenuWindow(props: NpcMenuWindowProps): ReactElement {
  const common = { title: props.title, initial: props.initial, widthU: SIZE.w, minHeightU: MIN_HEIGHT_U, maxHeightU: SIZE.h, inline: props.inline ?? false, onClose: props.onClose } as const;
  const retry = props.onRetry === undefined ? {} : { onRetry: props.onRetry };
  if (props.phase === "loading") return <Window {...common} view="loading" />;
  if (props.phase === "error") return <Window {...common} view="error" errorText={props.errorText ?? ""} {...retry} />;
  if (props.rows.length === 0) return <Window {...common} view="empty" emptyText={tn("loc.ui.npc.empty")} />;
  if (!props.rows.some((r) => r.state === "open")) return <Window {...common} view="disabled" disabledReason={disabledReasonOf(props.rows)} />;
  return (
    <Window {...common} view="ready">
      <div className="npc-menu" data-testid="npc-menu">
        <p className="npc-menu__hint">{tn("loc.ui.npc.hint")}</p>
        <ul className="npc-menu__list">
          {props.rows.map((r) => (
            <li key={r.serviceId} className="npc-menu__item" data-service-state={r.state}>
              {r.state === "open" ? (
                <Button label={r.label} state="idle" variant="secondary" onPress={() => props.onChoose(r.serviceId)} />
              ) : (
                <Button label={r.label} state="disabled" disabledReason={r.reason} variant="secondary" onPress={() => undefined} />
              )}
            </li>
          ))}
        </ul>
      </div>
    </Window>
  );
}
