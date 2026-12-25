// NPC 服务菜单窗口（P2-C14）：点 NPC 后列出它的服务。可用的是按钮，被挡的与客户端还接不上的禁用并写原因。
// 只显示传进来的服务端菜单整理结果（npc-menu-model.ts），不判距离与状态。状态：加载、正常、错误、禁用；没有服务的 NPC 只显示问候（w01 v3）。
// 左边半身立绘（有图才留位）；全部不可用（禁用）时照常显示招呼语和灰掉的选项，下面一行总原因（总指挥 2026-12-17）。
import type { ReactElement } from "react";
import type { ResourceId } from "../../../assets/manifest";
import { ArtImage, Tooltip, Window, type WindowProps } from "../../../ui";
import { WINDOW_SIZE } from "../window-layout";
import type { NpcRowView } from "./npc-menu-model";
import "./npc.css";

const SIZE = WINDOW_SIZE.npc;
/** 按内容定高的最小高度（设计单位）。 */
const MIN_HEIGHT_U = 160;

export interface NpcMenuWindowProps {
  /** NPC 名（标题）。 */
  readonly title: string;
  /** NPC 招呼语（配置里有台词用台词，没有用通用一句）。 */
  readonly greeting: string;
  /** 半身立绘资源 ID；null 不留立绘位。 */
  readonly bust: ResourceId | null;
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

// 一行一个选项：行首菱形标记、服务名左对齐；不可用的行尾一个弱化短标签，完整原因在悬停提示里。
function OptionRow({ row, onChoose }: { readonly row: NpcRowView; readonly onChoose: (serviceId: string) => void }): ReactElement {
  const open = row.state === "open";
  const item = (
    <button type="button" role="menuitem" className="npc-option" data-service-state={row.state} aria-disabled={open ? undefined : "true"} onClick={open ? () => onChoose(row.serviceId) : undefined}>
      <span className="npc-option__mark" aria-hidden="true" />
      <span className="npc-option__label">{row.label}</span>
      {open ? null : <span className="npc-option__tag">{row.tag}</span>}
    </button>
  );
  return (
    <li className="npc-options__row">
      {open ? (
        item
      ) : (
        <Tooltip content={row.reason} block besideClosest=".ui-window">
          {item}
        </Tooltip>
      )}
    </li>
  );
}

export function NpcMenuWindow(props: NpcMenuWindowProps): ReactElement {
  const common = { title: props.title, initial: props.initial, widthU: SIZE.w, minHeightU: MIN_HEIGHT_U, maxHeightU: SIZE.h, inline: props.inline ?? false, onClose: props.onClose } as const;
  const retry = props.onRetry === undefined ? {} : { onRetry: props.onRetry };
  if (props.phase === "loading") return <Window {...common} view="loading" />;
  if (props.phase === "error") return <Window {...common} view="error" errorText={props.errorText ?? ""} {...retry} />;
  const allClosed = props.rows.length > 0 && !props.rows.some((r) => r.state === "open");
  return (
    <Window {...common} view="ready">
      <div className="npc-dialog" data-testid="npc-menu" data-all-closed={allClosed ? "true" : "false"}>
        {props.bust === null ? null : (
          <div className="npc-dialog__side">
            <ArtImage id={props.bust} className="npc-dialog__bust" />
            {/* 立绘下的名牌（界面盘点 2026-12-25：名字原来只在标题栏）；读屏已从标题读到名字，这里不重复。 */}
            <span className="npc-dialog__name" aria-hidden="true">
              {props.title}
            </span>
          </div>
        )}
        <div className="npc-dialog__main">
          <p className="npc-dialog__greet">{props.greeting}</p>
          {/* 没有服务的 NPC（w01 v3 的任务 NPC）只显示问候，不出空菜单。 */}
          {props.rows.length === 0 ? null : (
            <ul className="npc-options" role="menu" aria-label={props.title}>
              {props.rows.map((r) => (
                <OptionRow key={r.serviceId} row={r} onChoose={props.onChoose} />
              ))}
            </ul>
          )}
          {allClosed ? <p className="npc-dialog__note">{disabledReasonOf(props.rows)}</p> : null}
        </div>
      </div>
    </Window>
  );
}
