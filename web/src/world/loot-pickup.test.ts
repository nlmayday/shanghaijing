// 拾取（P2-C13，S01：上行 PickupRequest = 108；结果是一条 AssetCommandResult，operation = PICKUP，逐件在 pickups）。
import { create } from "@bufbuild/protobuf";
import { describe, expect, it } from "vitest";
import type { LootDrop } from "../app/panels/loot/loot-model";
import { AssetCommandResultSchema, AssetResult } from "../gen/shj/v1/asset_pb";
import { AssetOperation } from "../gen/shj/v1/asset_types_pb";
import { EnvelopeSchema } from "../gen/shj/v1/common_pb";
import { ErrorCode } from "../gen/shj/v1/errors_pb";
import type { DownlinkMessage } from "../net";
import type { KnownPayload } from "../net/codec";
import { createLootPickup } from "./loot-pickup";

const drop = (dropId: string, name: string): LootDrop => ({
  dropId,
  name,
  quality: "ling",
  category: "equipment",
  count: 1,
  bound: false,
  owner: "self",
  protectUntilMs: null,
  expiresAtMs: 9_999_999,
  highValue: false,
  riskSoul: false,
});

function rig(retry = false) {
  const timers: { fn: () => void; ms: number }[] = [];
  const sent: { payload: KnownPayload; requestId: string | undefined }[] = [];
  const listeners: ((m: DownlinkMessage) => void)[] = [];
  let changes = 0;
  const settled: [string, boolean][] = [];
  let now = 1000;
  const drops = [drop("a", "青锋剑"), drop("b", "灵草"), drop("c", "铁矿")];
  const pickup = createLootPickup({
    send: (payload, requestId) => {
      sent.push({ payload, requestId });
      return requestId ?? "gen";
    },
    subscribeDownlink: (l) => {
      listeners.push(l);
      return () => listeners.splice(listeners.indexOf(l), 1);
    },
    drops: () => drops,
    now: () => now,
    noticeMs: 3000,
    toast: { ms: 2000, max: 3 },
    onChange: () => (changes += 1),
    onSettled: (requestId, ok) => settled.push([requestId, ok]),
    ...(retry ? { pendingRetry: { ms: 400, maxMs: 1600, attempts: 4, schedule: (fn: () => void, ms: number) => void timers.push({ fn, ms }) } } : {}),
  });
  const deliver = (m: DownlinkMessage): void => listeners.forEach((l) => l(m));
  const fire = (): void => timers.splice(0).forEach((t) => t.fn());
  return { pickup, sent, deliver, listeners, changes: () => changes, settled, advance: (ms: number) => (now += ms), timers, fire };
}

const item = (dropId: string, result: AssetResult, errorCode = ErrorCode.UNSPECIFIED) => ({ dropId, result, errorCode });
const resultMsg = (requestId: string, pickups: ReturnType<typeof item>[], operation = AssetOperation.PICKUP): DownlinkMessage => ({
  kind: "response",
  requestId,
  envelope: create(EnvelopeSchema, {
    requestId,
    payload: { case: "assetCommandResult", value: create(AssetCommandResultSchema, { requestId, operation, result: AssetResult.SUCCESS, pickups }) },
  }) as unknown as DownlinkMessage["envelope"],
});
const errorMsg = (requestId: string): DownlinkMessage => ({
  kind: "response",
  requestId,
  envelope: create(EnvelopeSchema, { requestId, payload: { case: "error", value: { code: ErrorCode.RATE_LIMITED, detail: "", fieldPaths: [] } } }) as unknown as DownlinkMessage["envelope"],
});

describe("拾取（P2-C13）", () => {
  it("单取与全取：一个 request_id 带一组掉落发 108，这些条目进入在途", () => {
    const r = rig();
    r.pickup.pick(["a"], "r1");
    r.pickup.pick(["b", "c"], "r2");
    expect(r.sent.map((s) => [s.payload.case, s.requestId])).toEqual([
      ["pickupRequest", "r1"],
      ["pickupRequest", "r2"],
    ]);
    const second = r.sent[1]?.payload;
    expect(second?.case === "pickupRequest" ? second.value.dropIds : []).toEqual(["b", "c"]);
    expect([...r.pickup.pending()].sort()).toEqual(["a", "b", "c"]);
    expect(r.changes()).toBe(2);
  });

  it("在途的条目不重发；全部在途时不发", () => {
    const r = rig();
    r.pickup.pick(["a"], "r1");
    r.pickup.pick(["a", "b"], "r2");
    r.pickup.pick(["a"], "r3");
    const ids = r.sent.map((s) => (s.payload.case === "pickupRequest" ? s.payload.value.dropIds : []));
    expect(ids).toEqual([["a"], ["b"]]);
  });

  it("逐件结果：成功不提示；被别人先拾取只提示“已被拾取”；保护中、背包满提示失败原因；到期与其他码不提示", () => {
    const r = rig();
    r.pickup.pick(["a", "b", "c"], "r1");
    r.deliver(
      resultMsg("r1", [
        item("a", AssetResult.REJECTED, ErrorCode.LOOT_ALREADY_PICKED),
        item("b", AssetResult.REJECTED, ErrorCode.BAG_FULL),
        item("c", AssetResult.REJECTED, ErrorCode.LOOT_EXPIRED),
      ]),
    );
    expect(r.pickup.pending().size).toBe(0);
    expect(r.pickup.notices()).toEqual([
      { dropId: "a", name: "青锋剑", kind: "taken" },
      { dropId: "b", name: "灵草", kind: "failed", reason: "bag_full" },
    ]);
    r.pickup.pick(["c"], "r2");
    r.deliver(resultMsg("r2", [item("c", AssetResult.SUCCESS), item("x", AssetResult.REJECTED, ErrorCode.LOOT_PROTECTED)]));
    expect(r.pickup.notices().map((n) => n.dropId)).toEqual(["a", "b"]);
  });

  it("提示按配置时长消失", () => {
    const r = rig();
    r.pickup.pick(["a"], "r1");
    r.deliver(resultMsg("r1", [item("a", AssetResult.REJECTED, ErrorCode.LOOT_PROTECTED)]));
    expect(r.pickup.notices()).toEqual([{ dropId: "a", name: "青锋剑", kind: "failed", reason: "protected" }]);
    r.advance(2999);
    expect(r.pickup.notices()).toHaveLength(1);
    r.advance(1);
    expect(r.pickup.notices()).toEqual([]);
  });

  it("请求被拒（错误应答，如限流）：条目退出在途，不提示；别的请求与别的操作的结果不动", () => {
    const r = rig();
    r.pickup.pick(["a"], "r1");
    r.pickup.pick(["b"], "r2");
    r.deliver(resultMsg("r2", [item("b", AssetResult.REJECTED, ErrorCode.LOOT_ALREADY_PICKED)], AssetOperation.SHOP_BUY));
    r.deliver(resultMsg("zz", [item("a", AssetResult.REJECTED, ErrorCode.LOOT_ALREADY_PICKED)]));
    expect([...r.pickup.pending()].sort()).toEqual(["a", "b"]);
    r.deliver(errorMsg("r1"));
    expect([...r.pickup.pending()]).toEqual(["b"]);
    expect(r.pickup.notices()).toEqual([]);
  });

  it("发出时返回 request_id，全部在途不发时返回 null；结果回来报全部成功与否（自动拾取据此退避）", () => {
    const r = rig();
    expect(r.pickup.pick(["a", "b"], "r1")).toBe("r1");
    expect(r.pickup.pick(["a"])).toBeNull();
    r.pickup.pick(["c"], "r2");
    r.pickup.pick(["c2"], "r3");
    r.deliver(resultMsg("r1", [item("a", AssetResult.SUCCESS), item("b", AssetResult.SUCCESS)]));
    r.deliver(resultMsg("r2", [item("c", AssetResult.REJECTED, ErrorCode.LOOT_OUT_OF_RANGE)]));
    r.deliver(errorMsg("r3"));
    expect(r.settled).toEqual([
      ["r1", true],
      ["r2", false],
      ["r3", false],
    ]);
  });

  it("释放后不再收下行", () => {
    const r = rig();
    r.pickup.dispose();
    expect(r.listeners).toHaveLength(0);
  });

  // 总指挥 2026-12-14：成功拾取在技能栏上方提示“获得 X ×N”，名称、品质、数量用发出时记下的掉落（结果回来时掉落已移除）。
  it("拾取提示：只有逐件成功的进提示，带发出时的名称、品质与数量，到时淡出", () => {
    const r = rig();
    const id = r.pickup.pick(["a", "b"], "rq-1");
    r.deliver(resultMsg(id ?? "", [item("a", AssetResult.SUCCESS), item("b", AssetResult.REJECTED, ErrorCode.LOOT_ALREADY_PICKED)]));
    expect(r.pickup.gains().map(({ name, quality, count }) => ({ name, quality, count }))).toEqual([{ name: "青锋剑", quality: "ling", count: 1 }]);
    r.advance(2000);
    expect(r.pickup.gains()).toEqual([]);
  });

  it("拾取提示：错误应答不进提示", () => {
    const r = rig();
    const id = r.pickup.pick(["c"], "rq-2");
    r.deliver(errorMsg(id ?? ""));
    expect(r.pickup.gains()).toEqual([]);
  });
});

describe("两人同时点同一件：对方的拾取还在处理（ASSET_PENDING）时静默退避重试，直到有确定结果（总指挥 2026-12-31）", () => {
  const pendingItem = (id: string) => item(id, AssetResult.FAILED_RETRYABLE, ErrorCode.ASSET_PENDING);
  const dropIdsOf = (p: KnownPayload | undefined): readonly string[] => (p?.case === "pickupRequest" ? p.value.dropIds : []);

  it("等一小会儿用新的 request_id 重发这一件；重发被告知已被拾取时提示“已被拾取”", () => {
    const r = rig(true);
    r.pickup.pick(["a"], "r1");
    r.deliver(resultMsg("r1", [pendingItem("a")]));
    expect(r.pickup.notices()).toEqual([]);
    expect(r.timers.map((t) => t.ms)).toEqual([400]);
    expect([...r.pickup.pending()]).toEqual(["a"]);
    r.fire();
    expect(r.sent).toHaveLength(2);
    expect(r.sent[1]?.requestId).toBeUndefined();
    expect(dropIdsOf(r.sent[1]?.payload)).toEqual(["a"]);
    r.deliver(resultMsg("gen", [item("a", AssetResult.FAILED_FINAL, ErrorCode.LOOT_ALREADY_PICKED)]));
    expect(r.pickup.notices()).toEqual([{ dropId: "a", name: "青锋剑", kind: "taken" }]);
    expect([...r.pickup.pending()]).toEqual([]);
  });

  it("仍是 ASSET_PENDING 就继续重试，间隔逐次翻倍到上限，期间不提示；拿到已被拾取才提示", () => {
    const r = rig(true);
    r.pickup.pick(["a"], "r1");
    r.deliver(resultMsg("r1", [pendingItem("a")]));
    const delays: number[] = [];
    for (let i = 0; i < 3; i += 1) {
      delays.push(...r.timers.map((t) => t.ms));
      r.fire();
      r.deliver(resultMsg("gen", [pendingItem("a")]));
      expect(r.pickup.notices()).toEqual([]);
      expect([...r.pickup.pending()]).toEqual(["a"]);
    }
    expect(delays).toEqual([400, 800, 1600]);
    expect(r.timers.map((t) => t.ms)).toEqual([1600]);
    r.fire();
    r.deliver(resultMsg("gen", [item("a", AssetResult.FAILED_FINAL, ErrorCode.LOOT_ALREADY_PICKED)]));
    expect(r.pickup.notices()).toEqual([{ dropId: "a", name: "青锋剑", kind: "taken" }]);
    expect([...r.pickup.pending()]).toEqual([]);
  });

  it("重试到上限仍在处理才提示（异常），不再发", () => {
    const r = rig(true);
    r.pickup.pick(["a"], "r1");
    r.deliver(resultMsg("r1", [pendingItem("a")]));
    for (let i = 0; i < 4; i += 1) {
      r.fire();
      r.deliver(resultMsg("gen", [pendingItem("a")]));
    }
    expect(r.sent).toHaveLength(5);
    expect(r.timers).toEqual([]);
    expect([...r.pickup.pending()]).toEqual([]);
    expect(r.pickup.notices()).toEqual([{ dropId: "a", name: "青锋剑", kind: "failed", reason: "pending" }]);
  });

  it("重试中拿到真的捡到：不提示失败，进获得提示", () => {
    const r = rig(true);
    r.pickup.pick(["a"], "r1");
    r.deliver(resultMsg("r1", [pendingItem("a")]));
    r.fire();
    r.deliver(resultMsg("gen", [pendingItem("a")]));
    r.fire();
    r.deliver(resultMsg("gen", [item("a", AssetResult.SUCCESS)]));
    expect(r.pickup.notices()).toEqual([]);
    expect(r.pickup.gains().map((g) => g.name)).toEqual(["青锋剑"]);
  });

  it("第一次收到 ASSET_PENDING 时先不提示（等重发的结果）", () => {
    const r = rig(true);
    r.pickup.pick(["a"], "r1");
    r.deliver(resultMsg("r1", [pendingItem("a")]));
    expect(r.pickup.notices()).toEqual([]);
  });

  it("同一单里别的件照常结算，只重发 ASSET_PENDING 的那件", () => {
    const r = rig(true);
    r.pickup.pick(["a", "b"], "r1");
    r.deliver(resultMsg("r1", [pendingItem("a"), item("b", AssetResult.SUCCESS)]));
    r.fire();
    expect(dropIdsOf(r.sent[1]?.payload)).toEqual(["a"]);
  });

  it("没配重发时照旧不提示、不重发", () => {
    const r = rig();
    r.pickup.pick(["a"], "r1");
    r.deliver(resultMsg("r1", [pendingItem("a")]));
    expect(r.sent).toHaveLength(1);
    expect(r.pickup.notices()).toEqual([]);
  });
});
