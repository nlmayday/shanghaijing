// 世界里服务端主动推送的错误（信封 request_id 为空，不是对哪条请求的应答）：出口被挡、交接被伤害打断、
// 过图与回城的位置事务失败，以及 ISS-395 交接超时复原（server/internal/world/scene 的 replyID(t, e, "", code)）。
// 以前没有订阅方，玩家什么都看不到；这里一律出一条提示，常见的几种换成具体文案（见 BY_PUSHED_CODE）。会话失效与版本不兼容由连接层断开并显示，这里不重复。
import { errorCopyKey } from "../i18n/errors";
import { hasCopy, type CopyKey } from "../i18n";
import type { DownlinkMessage } from "../net";
import { ErrorCode } from "../protocol/enums";
import { disconnectAction } from "../net/errors";

// 推送的错误码 → 具体文案（总指挥 2026-12-30 定稿）。推送的这些码只来自交接与出口（scene 的 replyID(t, e, "", code)），
// 玩家都还在原图原处；没列的码（目标图不可用、退还归营符时背包满等）用该码的通用文案。
const TRAVEL_INCOMPLETE = "loc.err.world_busy.travel";
const BY_PUSHED_CODE: ReadonlyMap<number, string> = new Map([
  [ErrorCode.TIMEOUT, "loc.err.timeout.travel"],
  // 战斗中踩出口被挡、交接中途受伤被打断：服务端推的是同一个码，一句话兼顾。
  [ErrorCode.WORLD_IN_COMBAT, "loc.err.world_in_combat.travel"],
  [ErrorCode.WORLD_BUSY, TRAVEL_INCOMPLETE],
  [ErrorCode.UNAVAILABLE, TRAVEL_INCOMPLETE],
  [ErrorCode.INTERNAL, TRAVEL_INCOMPLETE],
]);

export function pushedErrorCopyKey(code: ErrorCode): CopyKey {
  const key = BY_PUSHED_CODE.get(code);
  return key !== undefined && hasCopy(key) ? (key as CopyKey) : errorCopyKey(code);
}

type Subscribe = (listener: (message: DownlinkMessage) => void) => () => void;

export interface PushedErrorOptions {
  /** 同一错误码两次提示的最短间隔（毫秒，hud-config.json pushedErrorRepeatMs；总指挥 2026-12-30）：间隔从上次真正提示起算。 */
  readonly repeatMs: number;
  readonly now: () => number;
}

/** 订阅推送的错误，每条调一次 onNotice(文案键)（同码在间隔内只调一次）；返回退订。 */
export function watchPushedErrors(subscribe: Subscribe, onNotice: (key: CopyKey) => void, opts: PushedErrorOptions): () => void {
  const shownAt = new Map<number, number>();
  return subscribe((m) => {
    if (m.kind !== "push") return;
    const { payload } = m.envelope;
    if (payload.case !== "error" || disconnectAction(payload.value.code) !== "reconnect") return;
    const { code } = payload.value;
    const at = opts.now();
    const last = shownAt.get(code);
    if (last !== undefined && at - last < opts.repeatMs) return;
    shownAt.set(code, at);
    onNotice(pushedErrorCopyKey(code));
  });
}
