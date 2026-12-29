// 本机试验场的免登录进入（P1-D15 配套，总指挥 2026-12-29）。只在 make range 的开发服务里被加载（__SHJ_RANGE__），正式包里没有。
// POST <接口地址>/range/v1/enter 换一张进世界票据（与选角发的同一种），之后与选角进入走同一条流程（握手 → 进入世界 → 首个快照）；
// 网络层重连时再要一张。服务端进世界后把角色传送进私有试验场。
import type { CopyKey } from "../../i18n";
import type { AccountState, PendingTicket } from "../../state/account/store";
import type { TicketStoreLike } from "../../world/enter-session";
import type { EnterOutcome } from "../panels/roster/RosterPanel";

export const RANGE_ENTER_PATH = "/range/v1/enter";

export interface RangeTicket {
  readonly ticket: string;
  readonly gatewayPath: string;
  readonly characterId: string;
}

type FetchFn = (url: string, init: RequestInit) => Promise<Response>;

const isText = (v: unknown): v is string => typeof v === "string" && v.length > 0;

/** 要一张试验场票据；make range 没起、服务端拒绝或回复不完整时返回 null。 */
export async function requestRangeTicket(baseUrl: string, fetchFn: FetchFn): Promise<RangeTicket | null> {
  try {
    const res = await fetchFn(`${baseUrl}${RANGE_ENTER_PATH}`, { method: "POST" });
    if (!res.ok) return null;
    const body = (await res.json()) as Record<string, unknown>;
    const { ticket, gateway_path: gatewayPath, character_id: characterId } = body;
    return isText(ticket) && isText(gatewayPath) && isText(characterId) ? { ticket, gatewayPath, characterId } : null;
  } catch (err: unknown) {
    console.warn("[range-entry] enter request failed", err);
    return null;
  }
}

// 服务端不给票据到期时刻，票据拿到就用，按“不会提前过期”处理。
const pendingOf = (t: RangeTicket): PendingTicket => ({ ticket: t.ticket, gatewayPath: t.gatewayPath, expiresAtMs: Number.POSITIVE_INFINITY });

/** 供网络层取票的最小账号状态：第一张票据取走即清；重连时 selectCharacter 再向试验场要一张。 */
export function rangeTicketStore(baseUrl: string, first: RangeTicket, fetchFn: FetchFn): TicketStoreLike {
  let pending: PendingTicket | null = pendingOf(first);
  const state = (): AccountState => ({
    session: { status: "anonymous" },
    roster: { status: "idle" },
    lifecycles: {},
    operation: { status: "idle" },
    pendingTicket: pending,
  });
  return {
    get: state,
    selectCharacter: async () => {
      const next = await requestRangeTicket(baseUrl, fetchFn);
      pending = next === null ? null : pendingOf(next);
      return next !== null;
    },
    takeTicket: () => {
      const taken = pending;
      pending = null;
      return taken;
    },
  };
}

export interface RangeSessionModule {
  readonly enterFromRoster: (options: {
    readonly store: TicketStoreLike;
    readonly characterId: string;
    readonly baseUrl: string;
    readonly origin: string;
    readonly clientBuild: string;
    readonly now: () => number;
  }) => Promise<{ readonly ok: true } | { readonly ok: false; readonly copyKey: CopyKey }>;
}

export interface EnterRangeOptions {
  readonly baseUrl: string;
  readonly clientBuild: string;
  readonly now: () => number;
  readonly fetch?: FetchFn;
  readonly load?: () => Promise<RangeSessionModule>;
}

const UNAVAILABLE: EnterOutcome = { ok: false, copyKey: "loc.ui.range.unavailable" };

/** 点“进入试验场”：要票 → 懒加载世界侧 → 与选角进入同一流程 → 成功切世界页。 */
export async function enterRange(options: EnterRangeOptions): Promise<EnterOutcome> {
  const fetchFn: FetchFn = options.fetch ?? ((url, init) => fetch(url, init));
  const first = await requestRangeTicket(options.baseUrl, fetchFn);
  if (first === null) return UNAVAILABLE;
  try {
    const mod = await (options.load ?? (() => import("../../world/enter-session")))();
    const result = await mod.enterFromRoster({
      store: rangeTicketStore(options.baseUrl, first, fetchFn),
      characterId: first.characterId,
      baseUrl: options.baseUrl,
      origin: window.location.origin,
      clientBuild: options.clientBuild,
      now: options.now,
    });
    if (!result.ok) return { ok: false, copyKey: result.copyKey };
    window.location.hash = "#/world";
    return { ok: true };
  } catch (err: unknown) {
    console.error("[range-entry] enter failed", err);
    return UNAVAILABLE;
  }
}
