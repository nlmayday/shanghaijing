// 回城的输入（P2-C10）：回城键、读条中的 Esc、HUD 回城按钮换成上行 RecallStart（109）或 RecallCancel（110）。
// 是否在读条以服务端下发的读条状态为准；读条中移动由服务端判定打断，这里不发。
// 服务端拒绝自己发的回城请求（城内按 H 的 1054 等）时把错误码交给上层显示。
import { create } from "@bufbuild/protobuf";
import { ChannelKind, RecallCancelSchema, RecallStartSchema, type ChannelStarted } from "../gen/shj/v1/world_progress_pb";
import type { DownlinkMessage } from "../net";
import type { KnownPayload } from "../net/codec";
import { recallKeyIntent, type RecallIntent } from "./input/recall-input";

export interface RecallControlDeps {
  /** 自己进行中的读条（状态层 self.channel）。 */
  readonly channel: () => ChannelStarted | null;
  readonly send: (payload: KnownPayload) => string;
  readonly subscribeDownlink: (listener: (message: DownlinkMessage) => void) => () => void;
  /** 服务端以错误应答拒绝了自己发的回城开始或取消。 */
  readonly onError: (code: number) => void;
  /** 当前回城键（改键 UI-SET-002），每次按键取一次；不给用配置的缺省键。 */
  readonly recallKeys?: () => readonly string[];
}

export interface RecallControl {
  /** 一次按键；收下返回 true（调用方不再按别的键处理）。 */
  key(code: string): boolean;
  /** HUD 回城按钮。 */
  toggle(): void;
  dispose(): void;
}

const RECALL_KINDS: ReadonlySet<ChannelKind> = new Set([ChannelKind.RECALL, ChannelKind.CAMP_TALISMAN]);

/** 记着等应答的请求数上限：连按也只留最近几条，旧的应答不再报。 */
const MAX_PENDING = 4;

export function createRecallControl({ channel, send, subscribeDownlink, onError, recallKeys }: RecallControlDeps): RecallControl {
  let pending: readonly string[] = [];
  const unsubscribe = subscribeDownlink((m) => {
    if (m.kind !== "response" || !pending.includes(m.requestId)) return;
    pending = pending.filter((id) => id !== m.requestId);
    const { payload } = m.envelope;
    if (payload.case === "error") onError(payload.value.code);
  });
  const recalling = (): boolean => {
    const ch = channel();
    return ch !== null && RECALL_KINDS.has(ch.kind);
  };
  const dispatch = (intent: RecallIntent): void => {
    const id =
      intent === "start" ? send({ case: "recallStart", value: create(RecallStartSchema, {}) }) : send({ case: "recallCancel", value: create(RecallCancelSchema, {}) });
    pending = [...pending, id].slice(-MAX_PENDING);
  };
  return {
    key(code) {
      const intent = recallKeys === undefined ? recallKeyIntent(code, recalling()) : recallKeyIntent(code, recalling(), recallKeys());
      if (intent === null) return false;
      dispatch(intent);
      return true;
    },
    toggle() {
      dispatch(recalling() ? "cancel" : "start");
    },
    dispose: unsubscribe,
  };
}
