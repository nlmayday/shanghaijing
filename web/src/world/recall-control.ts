// 回城的输入（P2-C10）：回城键、读条中的 Esc、HUD 回城按钮换成上行 RecallStart（109）或 RecallCancel（110）。
// 是否在读条以服务端下发的读条状态为准；读条中移动由服务端判定打断，这里不发。
import { create } from "@bufbuild/protobuf";
import { ChannelKind, RecallCancelSchema, RecallStartSchema, type ChannelStarted } from "../gen/shj/v1/world_progress_pb";
import type { KnownPayload } from "../net/codec";
import { recallKeyIntent, type RecallIntent } from "./input/recall-input";

export interface RecallControlDeps {
  /** 自己进行中的读条（状态层 self.channel）。 */
  readonly channel: () => ChannelStarted | null;
  readonly send: (payload: KnownPayload) => string;
}

export interface RecallControl {
  /** 一次按键；收下返回 true（调用方不再按别的键处理）。 */
  key(code: string): boolean;
  /** HUD 回城按钮。 */
  toggle(): void;
}

const RECALL_KINDS: ReadonlySet<ChannelKind> = new Set([ChannelKind.RECALL, ChannelKind.CAMP_TALISMAN]);

export function createRecallControl({ channel, send }: RecallControlDeps): RecallControl {
  const recalling = (): boolean => {
    const ch = channel();
    return ch !== null && RECALL_KINDS.has(ch.kind);
  };
  const dispatch = (intent: RecallIntent): void => {
    if (intent === "start") send({ case: "recallStart", value: create(RecallStartSchema, {}) });
    else send({ case: "recallCancel", value: create(RecallCancelSchema, {}) });
  };
  return {
    key(code) {
      const intent = recallKeyIntent(code, recalling());
      if (intent === null) return false;
      dispatch(intent);
      return true;
    },
    toggle() {
      dispatch(recalling() ? "cancel" : "start");
    },
  };
}
