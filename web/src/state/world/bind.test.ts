import { describe, expect, it } from "vitest";
import type { DownlinkMessage, NetClient } from "../../net";
import { bindWorldStore } from "./bind";
import { createWorldStore } from "./store";
import { appearance, snapshotEnvelope, TEST_PARAMS, updateEnvelope } from "./testing/fixtures";

type FakeNet = Pick<NetClient, "subscribeDownlink" | "sendIntent"> & {
  emit(m: DownlinkMessage): void;
  readonly sent: Parameters<NetClient["sendIntent"]>[0][];
  listeners(): number;
};

function fakeNet(): FakeNet {
  const ls = new Set<(m: DownlinkMessage) => void>();
  const sent: FakeNet["sent"] = [];
  return {
    sent,
    subscribeDownlink(l) {
      ls.add(l);
      return () => ls.delete(l);
    },
    sendIntent(p) {
      sent.push(p);
      return "";
    },
    emit: (m) => ls.forEach((l) => l(m)),
    listeners: () => ls.size,
  };
}

const push = (envelope: ReturnType<typeof snapshotEnvelope>): DownlinkMessage => ({
  kind: "push",
  requestId: "",
  envelope: envelope as DownlinkMessage["envelope"],
});

describe("接到网络层下行", () => {
  it("快照与增量进入状态层；收到快照后回 ResumeAck（带快照 tick）", () => {
    const net = fakeNet();
    const store = createWorldStore(TEST_PARAMS);
    bindWorldStore(net, store, () => 0);
    net.emit(push(snapshotEnvelope(100, [appearance(7n)])));
    expect(store.get().entities.size).toBe(1);
    expect(net.sent).toHaveLength(1);
    expect(net.sent[0]?.case).toBe("resumeAck");
    expect(net.sent[0]?.case === "resumeAck" && net.sent[0].value.snapshotTick).toBe(100n);
    net.emit(push(updateEnvelope(101, { entered: [appearance(8n)] })));
    expect(store.get().entities.size).toBe(2);
    expect(net.sent).toHaveLength(1); // 增量不回确认
  });

  it("对 EnterWorldRequest 的回复（response）里的快照同样处理", () => {
    const net = fakeNet();
    const store = createWorldStore(TEST_PARAMS);
    bindWorldStore(net, store, () => 0);
    net.emit({ ...push(snapshotEnvelope(5, [])), kind: "response", requestId: "c-1" });
    expect(store.get().phase).toBe("ready");
    expect(net.sent).toHaveLength(1);
  });

  it("无关负载不影响状态；取消绑定后不再接收", () => {
    const net = fakeNet();
    const store = createWorldStore(TEST_PARAMS);
    const off = bindWorldStore(net, store, () => 0);
    off();
    expect(net.listeners()).toBe(0);
    net.emit(push(snapshotEnvelope(5, [])));
    expect(store.get().phase).toBe("empty");
  });
});
