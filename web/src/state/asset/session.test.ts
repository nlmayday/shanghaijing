import { create } from "@bufbuild/protobuf";
import { describe, expect, it } from "vitest";
import { AssetQueryStatus, AssetResult, AssetViewKind, AssetResultQueryReplySchema, type AssetCommand } from "../../gen/shj/v1/asset_pb";
import { ItemDiscardSchema } from "../../gen/shj/v1/asset_commands_pb";
import { AssetOperation, ContainerKind } from "../../gen/shj/v1/asset_types_pb";
import { ErrorCode } from "../../gen/shj/v1/errors_pb";
import { sequentialRequestIds } from "../../net/request-id";
import { createFakeClock } from "../../net/testing/fake-clock";
import { assetCommandSpec } from "./command";
import { createAssetSession, type AssetSession } from "./session";
import { createFakeAssetNet, TEST_NET_PARAMS, type FakeAssetNet } from "./testing/fake-net";
import { container, fullView, instance, mark, rejected, result, resultPayload, stack, sync, syncPayload, wallet, worldSnapshotPayload } from "./testing/fixtures";
import { containerEntries, walletOf } from "./view";

function setup(): { net: FakeAssetNet; session: AssetSession; clock: ReturnType<typeof createFakeClock> } {
  const net = createFakeAssetNet();
  const clock = createFakeClock(0);
  const session = createAssetSession({ net, clock, requestIds: sequentialRequestIds("a"), clientBuild: "test" });
  session.start();
  const viewReq = net.sentOf("assetViewRequest")[0];
  net.deliver(syncPayload(fullView()), viewReq?.requestId);
  return { net, session, clock };
}

const discard = (itemId = "eq-1", key = `discard:${itemId}`) =>
  assetCommandSpec(key, AssetOperation.ITEM_DISCARD, [itemId], { case: "itemDiscard", value: create(ItemDiscardSchema, { itemId, amount: 1n }) });

const commandsSent = (net: FakeAssetNet) => net.sentOf("assetCommand");
const queriesSent = (net: FakeAssetNet) => net.sentOf("assetResultQuery").map((s) => (s.payload.case === "assetResultQuery" ? s.payload.value.requestId : ""));
const phase = (session: AssetSession, key: string) => session.get().commands.get(key)?.phase;

describe("资产会话：进入世界取整份视图", () => {
  it("start 时请求全部视图，回复后背包与钱包就绪", () => {
    const { net, session } = setup();
    expect(net.sentOf("assetViewRequest")).toHaveLength(1);
    expect(containerEntries(session.get().assets, ContainerKind.BAG).map((e) => e.itemId)).toEqual(["eq-1", "st-1"]);
    expect(walletOf(session.get().assets, "lingshi")?.balance).toBe(1200n);
  });

  it("服务端主动推送的增量（击杀入账）直接进视图", () => {
    const { net, session } = setup();
    net.deliver(syncPayload(sync({ full: false, wallets: [wallet("lingshi", 1300n, 2n)] })));
    expect(walletOf(session.get().assets, "lingshi")?.balance).toBe(1300n);
  });
});

describe("命令等待模型", () => {
  it("每条命令一个 request_id，信封与命令体一致，并保存到得出结果为止", () => {
    const { net, session } = setup();
    expect(session.submit(discard())).toBe("sent");
    const [sent] = commandsSent(net);
    const body = sent?.payload.value as AssetCommand;
    expect(sent?.requestId).toBe("a-1");
    expect(body.requestId).toBe("a-1");
    expect(body.operation).toBe(AssetOperation.ITEM_DISCARD);
    expect(body.targetIds).toEqual(["eq-1"]);
    expect(body.configHashSeen).toBe("cfg-1");
    expect(body.clientBuild).toBe("test");
    expect(session.get().commands.get("discard:eq-1")).toMatchObject({ requestId: "a-1", phase: "pending" });
  });

  it("等待期间同一命令提交 100 次只发一条", () => {
    const { net, session } = setup();
    const outcomes = Array.from({ length: 100 }, () => session.submit(discard()));
    expect(commandsSent(net)).toHaveLength(1);
    expect(outcomes.filter((o) => o === "sent")).toHaveLength(1);
    expect(outcomes.slice(1).every((o) => o === "busy")).toBe(true);
  });

  it("成功：按结果里的视图更新，清掉待处理", () => {
    const { net, session } = setup();
    session.submit(discard());
    const views = sync({ full: false, containers: [container(ContainerKind.BAG, "bag", 30, ["st-1"], 2n)], removedItemIds: ["eq-1"] });
    net.deliver(resultPayload(result("a-1", AssetResult.SUCCESS, { views })), "a-1");
    expect(phase(session, "discard:eq-1")).toBe("success");
    expect(containerEntries(session.get().assets, ContainerKind.BAG).map((e) => e.itemId)).toEqual(["st-1"]);
  });

  it("被拒：带原因，视图不变；再提交用新的 request_id", () => {
    const { net, session } = setup();
    session.submit(discard());
    const before = session.get().assets;
    net.deliver(resultPayload(rejected("a-1", ErrorCode.ASSET_ITEM_LOCKED)), "a-1");
    expect(session.get().commands.get("discard:eq-1")).toMatchObject({ phase: "rejected", errorCode: ErrorCode.ASSET_ITEM_LOCKED });
    expect(session.get().assets).toBe(before);
    expect(session.submit(discard())).toBe("sent");
    expect(commandsSent(net).map((s) => s.requestId)).toEqual(["a-1", "a-2"]);
  });

  it("可重试失败：再提交沿用同一个 request_id 与同一条命令", () => {
    const { net, session } = setup();
    session.submit(discard());
    net.deliver(resultPayload(result("a-1", AssetResult.FAILED_RETRYABLE, { errorCode: ErrorCode.ASSET_LOCK_TIMEOUT })), "a-1");
    expect(phase(session, "discard:eq-1")).toBe("retryable");
    expect(session.submit(discard())).toBe("resent");
    const sent = commandsSent(net);
    expect(sent.map((s) => s.requestId)).toEqual(["a-1", "a-1"]);
    expect(sent[1]?.payload).toBe(sent[0]?.payload);
    expect(phase(session, "discard:eq-1")).toBe("pending");
  });

  it("最终失败：带原因，不自动重发", () => {
    const { net, session } = setup();
    session.submit(discard());
    net.deliver(resultPayload(result("a-1", AssetResult.FAILED_FINAL, { errorCode: ErrorCode.ASSET_INVARIANT_FROZEN })), "a-1");
    expect(session.get().commands.get("discard:eq-1")).toMatchObject({ phase: "failed", errorCode: ErrorCode.ASSET_INVARIANT_FROZEN });
    expect(commandsSent(net)).toHaveLength(1);
  });

  it("未知：只查询，不重发；查询期间不能再提交", () => {
    const { net, session } = setup();
    session.submit(discard());
    net.deliver(resultPayload(result("a-1", AssetResult.UNKNOWN, { errorCode: ErrorCode.TIMEOUT })), "a-1");
    expect(phase(session, "discard:eq-1")).toBe("querying");
    expect(queriesSent(net)).toEqual(["a-1"]);
    expect(session.submit(discard())).toBe("busy");
    expect(commandsSent(net)).toHaveLength(1);
  });
});

describe("请求超时与结果查询", () => {
  it("超时先发查询；查到结果前不允许同类新提交（换个物品也不行）", () => {
    const { net, session } = setup();
    session.submit(discard("eq-1"));
    net.issue({ kind: "unknown", requestId: "a-1" });
    expect(phase(session, "discard:eq-1")).toBe("querying");
    expect(queriesSent(net)).toEqual(["a-1"]);
    expect(session.submit(discard("st-1"))).toBe("blocked-querying");
    expect(commandsSent(net)).toHaveLength(1);
  });

  it("查到原结果（FOUND）按五种结果处理", () => {
    const { net, session } = setup();
    session.submit(discard());
    net.issue({ kind: "unknown", requestId: "a-1" });
    const reply = create(AssetResultQueryReplySchema, { requestId: "a-1", status: AssetQueryStatus.FOUND, result: rejected("a-1", ErrorCode.ASSET_NOT_FOUND) });
    net.deliver({ case: "assetResultQueryReply", value: reply }, net.sentOf("assetResultQuery")[0]?.requestId);
    expect(session.get().commands.get("discard:eq-1")).toMatchObject({ phase: "rejected", errorCode: ErrorCode.ASSET_NOT_FOUND });
    expect(session.submit(discard("st-1"))).toBe("sent");
  });

  it("仍在处理（IN_PROGRESS）：过一个请求超时再查，不重发", () => {
    const { net, session, clock } = setup();
    session.submit(discard());
    net.issue({ kind: "unknown", requestId: "a-1" });
    net.deliver({ case: "assetResultQueryReply", value: create(AssetResultQueryReplySchema, { requestId: "a-1", status: AssetQueryStatus.IN_PROGRESS }) });
    expect(phase(session, "discard:eq-1")).toBe("querying");
    clock.advance(TEST_NET_PARAMS.requestTimeoutMs - 1);
    expect(queriesSent(net)).toEqual(["a-1"]);
    clock.advance(1);
    expect(queriesSent(net)).toEqual(["a-1", "a-1"]);
    expect(commandsSent(net)).toHaveLength(1);
  });

  it("服务端没收到过（NOT_FOUND）：变为可重试，允许原 request_id 重发", () => {
    const { net, session } = setup();
    session.submit(discard());
    net.issue({ kind: "unknown", requestId: "a-1" });
    net.deliver({ case: "assetResultQueryReply", value: create(AssetResultQueryReplySchema, { requestId: "a-1", status: AssetQueryStatus.NOT_FOUND }) });
    expect(phase(session, "discard:eq-1")).toBe("retryable");
    expect(session.submit(discard())).toBe("resent");
    expect(commandsSent(net).map((s) => s.requestId)).toEqual(["a-1", "a-1"]);
  });

  it("查询本身超时：再查一次", () => {
    const { net, session } = setup();
    session.submit(discard());
    net.issue({ kind: "unknown", requestId: "a-1" });
    const queryEnvelopeId = net.sentOf("assetResultQuery")[0]?.requestId ?? "";
    net.issue({ kind: "unknown", requestId: queryEnvelopeId });
    expect(queriesSent(net)).toEqual(["a-1", "a-1"]);
  });
});

describe("断线重连", () => {
  it("重连期间保留旧视图；回来后取整份视图，并用服务端的进行中命令恢复等待状态，钱包从不为 0", () => {
    const { net, session } = setup();
    const balances: (bigint | null)[] = [];
    session.subscribe(() => balances.push(walletOf(session.get().assets, "lingshi")?.balance ?? null));
    session.submit(discard());
    net.setStatus("reconnecting");
    net.issue({ kind: "unknown", requestId: "a-1" });
    expect(walletOf(session.get().assets, "lingshi")?.balance).toBe(1200n);
    net.setStatus("online");
    net.deliver(worldSnapshotPayload());
    const viewReqs = net.sentOf("assetViewRequest");
    expect(viewReqs).toHaveLength(2);
    // 服务端说：a-1 仍在处理，另有一条本客户端不知道的命令 x-9 在处理（例如换设备前发出的）。
    const reconnectView = fullView();
    reconnectView.pending = [mark("a-1", AssetOperation.ITEM_DISCARD, ["eq-1"]), mark("x-9", AssetOperation.ITEM_EQUIP, ["eq-3"])];
    net.deliver(syncPayload(reconnectView), viewReqs[1]?.requestId);
    expect(phase(session, "discard:eq-1")).toBe("querying");
    const restored = [...session.get().commands.values()].find((c) => c.requestId === "x-9");
    expect(restored).toMatchObject({ phase: "querying", operation: AssetOperation.ITEM_EQUIP, targetIds: ["eq-3"] });
    expect(queriesSent(net)).toContain("x-9");
    expect(session.isTargetBusy("eq-3")).toBe(true);
    expect(balances.every((b) => b === 1200n)).toBe(true);
  });
});

// DEC-2026-162：断线时资产命令不排队。断线与重连期间资产按钮禁用（“连接恢复后再操作”），重连后先查未决命令再放开。
describe("断线不排队（DEC-2026-162）", () => {
  it("断线时不发命令，提交返回 blocked-offline，连接状态为 offline", () => {
    const { net, session } = setup();
    net.setStatus("reconnecting");
    expect(session.get().link).toBe("offline");
    expect(session.submit(discard())).toBe("blocked-offline");
    expect(commandsSent(net)).toHaveLength(0);
  });

  it("重连后先取整份视图、查未决命令；都回来之前仍不放开，全部回来后才能提交", () => {
    const { net, session } = setup();
    session.submit(discard());
    net.setStatus("reconnecting");
    net.setStatus("online");
    net.deliver(worldSnapshotPayload());
    expect(session.get().link).toBe("resyncing");
    expect(queriesSent(net)).toContain("a-1");
    expect(session.submit(discard("st-1"))).toBe("blocked-offline");
    const viewReqs = net.sentOf("assetViewRequest");
    net.deliver(syncPayload(fullView()), viewReqs[1]?.requestId);
    expect(session.get().link).toBe("resyncing");
    const q = net.sentOf("assetResultQuery").at(-1);
    net.deliver({ case: "assetResultQueryReply", value: create(AssetResultQueryReplySchema, { requestId: "a-1", status: AssetQueryStatus.FOUND, result: result("a-1", AssetResult.SUCCESS) }) }, q?.requestId);
    expect(session.get().link).toBe("online");
    expect(session.submit(discard("st-1"))).toBe("sent");
  });

  it("首次取视图之前也算未就绪：视图回来才放开", () => {
    const net = createFakeAssetNet();
    const session = createAssetSession({ net, clock: createFakeClock(0), requestIds: sequentialRequestIds("b"), clientBuild: "test" });
    session.start();
    expect(session.get().link).toBe("resyncing");
    net.deliver(syncPayload(fullView()), net.sentOf("assetViewRequest")[0]?.requestId);
    expect(session.get().link).toBe("online");
  });
});

describe("待处理锁定", () => {
  it("服务端标为待处理的实例与堆叠锁定，不能发起其他操作", () => {
    const { net, session } = setup();
    net.deliver(syncPayload(sync({ full: false, items: [instance("eq-1", { version: 2n, pendingRequestId: "other" })], stacks: [stack("st-1", 12n, { version: 2n, pendingRequestId: "other" })] })));
    expect(session.isTargetBusy("eq-1")).toBe(true);
    expect(session.isTargetBusy("st-1")).toBe(true);
    expect(session.isTargetBusy("eq-2")).toBe(false);
    expect(session.submit(discard("eq-1"))).toBe("blocked-target");
    expect(commandsSent(net)).toHaveLength(0);
  });

  it("自己进行中的命令涉及的对象也锁定；有结果后解锁", () => {
    const { net, session } = setup();
    session.submit(discard("eq-1"));
    expect(session.isTargetBusy("eq-1")).toBe(true);
    expect(session.submit(discard("eq-1", "sell:eq-1"))).toBe("blocked-target");
    net.deliver(resultPayload(rejected("a-1", ErrorCode.ASSET_ITEM_LOCKED)), "a-1");
    expect(session.isTargetBusy("eq-1")).toBe(false);
  });

  it("服务端清标记：带 views 的结果以 pending_cleared 为准，客户端不自己清（S07b）", () => {
    const { net, session } = setup();
    net.deliver(syncPayload(sync({ full: false, pending: [mark("a-1", AssetOperation.ITEM_DISCARD, ["eq-1"])] })));
    session.submit(discard("eq-1"));
    // 结果带 views 但没列 a-1：标记保留（服务端没说清）。
    net.deliver(resultPayload(result("a-1", AssetResult.SUCCESS, { views: sync({ full: false }) })), "a-1");
    expect(session.get().assets.pendingMarks.has("a-1")).toBe(true);
    // 服务端列出 a-1：清掉。
    net.deliver(syncPayload(sync({ full: false, pendingCleared: ["a-1"] })));
    expect(session.get().assets.pendingMarks.has("a-1")).toBe(false);
  });

  it("没带 views 的结果仍按 request_id 清标记（兜底）", () => {
    const { net, session } = setup();
    net.deliver(syncPayload(sync({ full: false, pending: [mark("a-1", AssetOperation.ITEM_DISCARD, ["eq-1"])] })));
    session.submit(discard("eq-1"));
    net.deliver(resultPayload(rejected("a-1", ErrorCode.ASSET_ITEM_LOCKED)), "a-1");
    expect(session.get().assets.pendingMarks.has("a-1")).toBe(false);
  });

  it("整份视图只替换 kinds_included 列出的种类，恢复标记也以它为准（S07b）", () => {
    const { net, session } = setup();
    session.requestView();
    const id = net.sentOf("assetViewRequest")[1]?.requestId;
    // 请求的是全部种类，但服务端只列钱包：容器保留；pending 不在列，不恢复命令。
    net.deliver(syncPayload(sync({ full: true, kindsIncluded: [AssetViewKind.WALLETS], wallets: [wallet("lingshi", 5n, 9n)], pending: [mark("z-9", AssetOperation.ITEM_DISCARD, ["eq-1"])] })), id);
    expect(walletOf(session.get().assets, "lingshi")?.balance).toBe(5n);
    expect(containerEntries(session.get().assets, ContainerKind.BAG)).toHaveLength(2);
    expect(session.get().assets.pendingMarks.size).toBe(0);
  });

  it("状态层没有本地写资产的入口", () => {
    const { session } = setup();
    const api = Object.keys(session).sort();
    expect(api).toEqual(["dismiss", "dispose", "get", "isTargetBusy", "query", "requestView", "start", "submit", "subscribe"]);
  });
});
