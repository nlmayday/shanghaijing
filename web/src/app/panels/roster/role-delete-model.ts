// 删除角色与恢复的视图模型（P2-C11；04_ux/02 §4.1 UI-ROLE-003；02_requirements/15 §3.3）。
// 全是服务端下发的视图：能否删除（阻止原因，含次数上限）、回收期天数、删除次数、回收期到期时刻、能否恢复都由服务端给，
// 客户端不按次数或槽位自己判定。账号合同落地后由它映射到这里。

export const ROLE_DELETE_SCREEN = "UI-ROLE-003";

/** 服务端给的删除阻止原因（15 §3.3 第 2 条、第 5 条）。 */
export const DELETE_BLOCKS = ["sect_leader", "bounty", "vein_roster", "online", "quota"] as const;
export type DeleteBlock = (typeof DELETE_BLOCKS)[number];

/** 不阻止删除、但要展示的事项（市场托管与已确认分红照常结算）。 */
export const DELETE_NOTES = ["market_escrow", "dividend"] as const;
export type DeleteNote = (typeof DELETE_NOTES)[number];

export interface DeleteQuota {
  /** 统计窗口内已发起的删除次数与上限（服务端给）。 */
  readonly used: number;
  readonly limit: number;
  readonly windowDays: number;
  /** 达到上限时，下一次可以发起删除的时刻（服务端给，绝对时间）；没到上限为空。 */
  readonly nextAvailableAtMs: number | null;
}

export interface RoleDeleteView {
  readonly characterId: string;
  readonly name: string;
  /** 回收期天数（服务端给）。 */
  readonly recycleDays: number;
  readonly blocks: readonly DeleteBlock[];
  readonly quota: DeleteQuota;
  readonly notes: readonly DeleteNote[];
}

/** 服务端给的恢复阻止原因：没有空槽时先释放一个槽位。 */
export type RestoreBlock = "no_slot";

export type RoleLifecycle =
  | { readonly state: "active" }
  | {
      readonly state: "pending_delete";
      /** 回收期到期、永久删除的时刻（服务端给的绝对时间戳，不存剩余秒数）。 */
      readonly purgeAtMs: number;
      readonly restoreBlock: RestoreBlock | null;
    };

/** 删除、恢复命令的状态（调用方按服务端结果给出）。 */
export type RoleCommand =
  | { readonly state: "idle" | "pending" | "querying" | "success" }
  | { readonly state: "error"; readonly errorText: string };

const MS_PER_MIN = 60_000;
const MIN_PER_HOUR = 60;
const HOUR_PER_DAY = 24;

export interface Remaining {
  readonly days: number;
  readonly hours: number;
  readonly minutes: number;
}

/** 回收期剩余时间：按到期时刻与当前时刻算，向下取整到分；已到期为 0。 */
export function remainingParts(purgeAtMs: number, nowMs: number): Remaining {
  const totalMin = Math.max(0, Math.floor((purgeAtMs - nowMs) / MS_PER_MIN));
  const minutes = totalMin % MIN_PER_HOUR;
  const totalHours = Math.floor(totalMin / MIN_PER_HOUR);
  return { days: Math.floor(totalHours / HOUR_PER_DAY), hours: totalHours % HOUR_PER_DAY, minutes };
}

const pad = (n: number): string => String(n).padStart(2, "0");

/** 绝对时刻的本地显示（年-月-日 时:分）。 */
export function formatMoment(ms: number): string {
  const d = new Date(ms);
  return `${d.getFullYear()}-${pad(d.getMonth() + 1)}-${pad(d.getDate())} ${pad(d.getHours())}:${pad(d.getMinutes())}`;
}
