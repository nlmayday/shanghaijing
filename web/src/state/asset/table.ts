// 命令表（P2-C01）：每个按钮键一条命令，保存 request_id 到得出结果为止（04_ux/01 §5、05_technology/02 §2）。
// 纯数据与判断，状态变化由 session.ts 按服务端消息驱动。
import { AssetResult } from "../../gen/shj/v1/asset_pb";
import type { AssetOperation } from "../../gen/shj/v1/asset_types_pb";
import type { ErrorCode } from "../../gen/shj/v1/errors_pb";
import { markedPending, type AssetState } from "./view";

/**
 * pending 已发出等结果；querying 结果未知（超时、断线、服务端回 UNKNOWN、重连恢复），只查询不重发；
 * success 已提交；rejected 被拒，无变更；retryable 未提交的失败，可用同一 request_id 重发；failed 最终失败。
 */
export type CommandPhase = "pending" | "querying" | "success" | "rejected" | "retryable" | "failed";

export interface CommandEntry {
  readonly key: string;
  readonly requestId: string;
  readonly operation: AssetOperation;
  readonly targetIds: readonly string[];
  readonly phase: CommandPhase;
  /** 原因码（成功与进行中为 UNSPECIFIED）。 */
  readonly errorCode: ErrorCode;
  /** 重连后由服务端的待处理标记恢复出来的命令（本客户端不知道它的命令体，只能查询）。 */
  readonly restored: boolean;
  /** 接取任务因同类已满被拒时服务端给的类别与上限（ISS-325②，QuestKind 数值）；其余没有。 */
  readonly slotFull?: { readonly kind: number; readonly cap: number };
  /** 技能装配违反规则被拒时服务端给的违规种类（LoadoutViolation 数值）、技能与节点（P2-A09b）；其余没有。 */
  readonly loadoutRejected?: { readonly violation: number; readonly skillId: string; readonly node: number };
}

/**
 * 与服务端的连接对资产命令意味着什么（DEC-2026-162：断线不排队）：
 * online 可提交；offline 断线或重连中，资产按钮禁用；resyncing 已连上，正在取整份视图并查未决命令，查完才放开。
 */
export type AssetLink = "online" | "offline" | "resyncing";

export interface AssetSnapshot {
  readonly assets: AssetState;
  /** 按按钮键。 */
  readonly commands: ReadonlyMap<string, CommandEntry>;
  readonly link: AssetLink;
}

export type SubmitOutcome = "sent" | "resent" | "busy" | "blocked-querying" | "blocked-target" | "blocked-offline";

export const isActive = (e: CommandEntry): boolean => e.phase === "pending" || e.phase === "querying";

/** 服务端结果 → 命令阶段。未指定按未知处理（只查询，不重发）。 */
export function phaseOfResult(result: AssetResult): CommandPhase {
  switch (result) {
    case AssetResult.SUCCESS:
      return "success";
    case AssetResult.REJECTED:
      return "rejected";
    case AssetResult.FAILED_RETRYABLE:
      return "retryable";
    case AssetResult.FAILED_FINAL:
      return "failed";
    default:
      return "querying";
  }
}

export function entryByRequestId(snapshot: AssetSnapshot, requestId: string): CommandEntry | null {
  for (const e of snapshot.commands.values()) if (e.requestId === requestId) return e;
  return null;
}

/** 对象是否被占用：服务端标了待处理，或自己有进行中的命令涉及它。被占用的对象不能再发起操作。 */
export function targetBusy(snapshot: AssetSnapshot, id: string): boolean {
  if (markedPending(snapshot.assets, id)) return true;
  for (const e of snapshot.commands.values()) if (isActive(e) && e.targetIds.includes(id)) return true;
  return false;
}

/** 同类操作有结果未知、正在查询的命令时，不允许新的同类提交（04_ux/02 §7“请求超时”）。 */
export function operationQuerying(snapshot: AssetSnapshot, operation: AssetOperation): boolean {
  for (const e of snapshot.commands.values()) if (e.phase === "querying" && e.operation === operation) return true;
  return false;
}
