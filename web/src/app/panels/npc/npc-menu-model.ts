// NPC 服务菜单的数据整理（P2-C14）：服务端菜单（NpcServiceMenu）→ 显示行。只按服务端给的 open、closed_reason、
// block_code 显示，客户端不判距离与状态（菜单是打开那一刻的判定，真正执行时服务端再逐条检查）。
// 本阶段未开放（NOT_OPEN）的不显示入口；客户端还接不上的服务（市场、炼器等，或开关关着的窗口）显示“即将开放”。
import { ErrorCode } from "../../../gen/shj/v1/errors_pb";
import { NpcServiceClosedReason, NpcServiceType, type NpcServiceMenu } from "../../../gen/shj/v1/world_npc_pb";
import { QuestState } from "../../../gen/shj/v1/world_progress_pb";
import { serviceName } from "../../../i18n/npc";

export type NpcRowState = "open" | "blocked" | "soon";

export interface NpcMenuRow {
  readonly serviceId: string;
  readonly type: NpcServiceType;
  readonly nameKey: string;
  readonly state: NpcRowState;
  /** state 为 blocked 时挡住它的错误码；其余为 UNSPECIFIED。 */
  readonly blockCode: ErrorCode;
}

export interface NpcRowView {
  readonly serviceId: string;
  readonly label: string;
  readonly state: NpcRowState;
  /** 不可用时行尾的短标签（“战斗中”“即将开放”）；可用时为空串。 */
  readonly tag: string;
  /** 不可用的完整原因（悬停提示）；可用时为空串。 */
  readonly reason: string;
}

export interface RowCopy {
  readonly block: (code: ErrorCode) => { readonly tag: string; readonly text: string };
  readonly soon: { readonly tag: string; readonly text: string };
}

/** 服务端菜单 → 显示行；supported 说明客户端现在能不能打开这类服务。 */
export function menuRows(menu: NpcServiceMenu, supported: (type: NpcServiceType) => boolean): readonly NpcMenuRow[] {
  return menu.services
    // 任务类服务不出行：任务在菜单里逐条列出（P2-C08）。
    .filter((s) => s.closedReason !== NpcServiceClosedReason.NOT_OPEN && s.type !== NpcServiceType.QUEST)
    .map((s) => {
      const state: NpcRowState = !supported(s.type) ? "soon" : s.open ? "open" : "blocked";
      return { serviceId: s.serviceId, type: s.type, nameKey: s.nameKey, state, blockCode: state === "blocked" ? s.blockCode : ErrorCode.UNSPECIFIED };
    });
}

/** 菜单里有可接或可交付的任务（P2-C08）。 */
export function hasQuestRows(menu: Pick<NpcServiceMenu, "quests">): boolean {
  return menu.quests.some((q) => q.state === QuestState.AVAILABLE || q.state === QuestState.COMPLETABLE);
}

/** 只有一项可用服务、没有被挡的、也没有任务可接可交：跳过菜单直接打开它；否则 null。 */
export function autoOpenRow(rows: readonly NpcMenuRow[], menu?: Pick<NpcServiceMenu, "quests">): NpcMenuRow | null {
  if (menu !== undefined && hasQuestRows(menu)) return null;
  const open = rows.filter((r) => r.state === "open");
  const blocked = rows.some((r) => r.state === "blocked");
  return open.length === 1 && !blocked ? (open[0] ?? null) : null;
}

/** 面板状态：没有行为空；没有可用的为禁用；否则正常。 */
export function menuView(rows: readonly NpcMenuRow[]): "empty" | "disabled" | "ready" {
  if (rows.length === 0) return "empty";
  return rows.some((r) => r.state === "open") ? "ready" : "disabled";
}

export function rowViews(rows: readonly NpcMenuRow[], copy: RowCopy): readonly NpcRowView[] {
  return rows.map((r) => {
    const why = r.state === "blocked" ? copy.block(r.blockCode) : r.state === "soon" ? copy.soon : { tag: "", text: "" };
    return { serviceId: r.serviceId, label: serviceName(r.nameKey, r.type), state: r.state, tag: why.tag, reason: why.text };
  });
}
