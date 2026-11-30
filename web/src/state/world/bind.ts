// 把世界状态层接到网络层下行：快照（含对 EnterWorldRequest 的回复）、增量、复活结果进入状态层；
// 收到快照后回 ResumeAck（15 §4 重连顺序的客户端确认）。
import { create } from "@bufbuild/protobuf";
import { ResumeAckSchema } from "../../gen/shj/v1/world_pb";
import type { NetClient } from "../../net";
import type { WorldStore } from "./store";

export function bindWorldStore(
  net: Pick<NetClient, "subscribeDownlink" | "sendIntent"> & Partial<Pick<NetClient, "subscribeState">>,
  store: WorldStore,
  now: () => number,
): () => void {
  // 重连时清空快照前缓存：旧连接上缓存的增量与新连接的快照无关。
  const offState = net.subscribeState?.((s) => {
    if (s.status === "reconnecting") store.clearPending();
  });
  const offDownlink = net.subscribeDownlink((message) => {
    const { envelope } = message;
    const applied = store.applyEnvelope(envelope, now());
    if (applied && envelope.payload.case === "worldSnapshot") {
      net.sendIntent({
        case: "resumeAck",
        value: create(ResumeAckSchema, { snapshotTick: envelope.serverTick }),
      });
    }
  });
  return () => {
    offState?.();
    offDownlink();
  };
}
