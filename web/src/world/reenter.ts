// 断线重连后重发 EnterWorldRequest（P1-C12，P1-C16 遗留；15 §4 重连顺序、world.proto EnterWorldRequest 注释）。
// 连接层重连后只恢复握手，角色还在世界里的话要再发一次进入请求，服务端回 RESUME 快照，状态层整体替换。
import { create } from "@bufbuild/protobuf";
import { EnterWorldRequestSchema } from "../gen/shj/v1/world_pb";
import type { ConnectionState, NetClient } from "../net";

export type ReenterNet = Pick<NetClient, "sendIntent" | "subscribeState" | "subscribeDownlink" | "getState">;

export interface ReenterDeps {
  readonly net: ReenterNet;
  /** 客户端当前持有的地图内容哈希（取状态层最新值）。 */
  readonly mapContentHash: () => string;
  /** 服务端拒绝重新进入时通知，参数是错误码。 */
  readonly onRejected: (code: number) => void;
}

const DROPPED: ReadonlySet<ConnectionState["status"]> = new Set(["reconnecting", "gave-up", "connecting", "handshaking"]);

export function watchReenter(deps: ReenterDeps): () => void {
  const { net } = deps;
  // 首次进入由 enterWorld 负责；这里只看“掉线之后又上线”。
  let dropped = net.getState().status !== "online";
  let pendingId: string | null = null;

  const offState = net.subscribeState((state) => {
    if (DROPPED.has(state.status)) {
      dropped = true;
      return;
    }
    if (state.status !== "online" || !dropped) return;
    dropped = false;
    pendingId = net.sendIntent({
      case: "enterWorldRequest",
      value: create(EnterWorldRequestSchema, { mapContentHash: deps.mapContentHash() }),
    });
  });

  const offDown = net.subscribeDownlink((message) => {
    if (pendingId === null || message.requestId !== pendingId) return;
    const { payload } = message.envelope;
    if (payload.case === "error") {
      pendingId = null;
      deps.onRejected(payload.value.code);
    } else if (payload.case === "worldSnapshot") {
      pendingId = null;
    }
  });

  return () => {
    offState();
    offDown();
  };
}
