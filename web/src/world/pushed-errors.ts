// 世界里服务端主动推送的错误（信封 request_id 为空，不是对哪条请求的应答）：出口被挡、交接被伤害打断、
// 过图与回城的位置事务失败，以及 ISS-395 交接超时复原（server/internal/world/scene 的 replyID(t, e, "", code)）。
// 以前没有订阅方，玩家什么都看不到；这里一律出一条提示。推送的超时只来自交接兜底，玩家没离开原图，
// 换成“传送超时，已回到原处”的专门文案（后端 2026-12-30）。会话失效与版本不兼容由连接层断开并显示，这里不重复。
import { errorCopyKey } from "../i18n/errors";
import { hasCopy, type CopyKey } from "../i18n";
import type { DownlinkMessage } from "../net";
import { ErrorCode } from "../protocol/enums";
import { disconnectAction } from "../net/errors";

const TRAVEL_TIMEOUT_KEY = "loc.err.timeout.travel";

export function pushedErrorCopyKey(code: ErrorCode): CopyKey {
  if (code === ErrorCode.TIMEOUT && hasCopy(TRAVEL_TIMEOUT_KEY)) return TRAVEL_TIMEOUT_KEY as CopyKey;
  return errorCopyKey(code);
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
