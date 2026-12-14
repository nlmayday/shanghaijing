// 地面掉落进状态层（P2-C13，S01：快照 ground_drops = 9，增量 ground_drop_upsert = 16、ground_drop_removed = 17）。
import { create, type MessageInitShape } from "@bufbuild/protobuf";
import { describe, expect, it } from "vitest";
import { WorldEventSchema } from "../../gen/shj/v1/world_pb";
import { GroundDropRemoveReason, GroundDropSchema } from "../../gen/shj/v1/world_loot_pb";
import { createWorldStore } from "./store";
import { snapshotEnvelope, TEST_PARAMS, updateEnvelope } from "./testing/fixtures";

const ev = (event: MessageInitShape<typeof WorldEventSchema>) => create(WorldEventSchema, event);
const drop = (dropId: string, amount = 1n) => create(GroundDropSchema, { dropId, amount, qualityId: "ling" });

function withSnapshot(drops: readonly string[]) {
  const store = createWorldStore(TEST_PARAMS);
  const env = snapshotEnvelope(100, []);
  if (env.payload.case !== "worldSnapshot") throw new Error("fixture");
  env.payload.value.groundDrops = drops.map((id) => drop(id));
  store.applyEnvelope(env, 0);
  return store;
}

describe("地面掉落（P2-C13）", () => {
  it("快照带拾取距离 pickup_range_mm（A13，毫米）；快照前与没下发时为 0", () => {
    expect(createWorldStore(TEST_PARAMS).get().pickupRangeMm).toBe(0);
    expect(withSnapshot([]).get().pickupRangeMm).toBe(0);
    const store = createWorldStore(TEST_PARAMS);
    const env = snapshotEnvelope(100, []);
    if (env.payload.case !== "worldSnapshot") throw new Error("fixture");
    env.payload.value.pickupRangeMm = 3000;
    store.applyEnvelope(env, 0);
    expect(store.get().pickupRangeMm).toBe(3000);
  });

  it("快照带地面掉落：按 drop_id 进状态；没有时为空", () => {
    expect(withSnapshot([]).get().groundDrops.size).toBe(0);
    const s = withSnapshot(["a", "b"]);
    expect([...s.get().groundDrops.keys()]).toEqual(["a", "b"]);
    expect(s.get().lastDropRemoved).toBeNull();
  });

  it("增量：新增与整条替换按 drop_id；移除带原因记下", () => {
    const s = withSnapshot(["a"]);
    s.applyEnvelope(updateEnvelope(101, { events: [ev({ event: { case: "groundDropUpsert", value: drop("b") } }), ev({ event: { case: "groundDropUpsert", value: drop("a", 5n) } })] }), 50);
    expect(s.get().groundDrops.get("a")?.amount).toBe(5n);
    expect(s.get().groundDrops.has("b")).toBe(true);
    s.applyEnvelope(updateEnvelope(102, { events: [ev({ event: { case: "groundDropRemoved", value: { dropId: "a", reason: GroundDropRemoveReason.PICKED } } })] }), 100);
    expect([...s.get().groundDrops.keys()]).toEqual(["b"]);
    expect(s.get().lastDropRemoved).toEqual({ dropId: "a", reason: GroundDropRemoveReason.PICKED, tick: 102 });
  });

  it("移除不存在的掉落：表不变，原因照记", () => {
    const s = withSnapshot(["a"]);
    const before = s.get().groundDrops;
    s.applyEnvelope(updateEnvelope(101, { events: [ev({ event: { case: "groundDropRemoved", value: { dropId: "zz", reason: GroundDropRemoveReason.EXPIRED } } })] }), 50);
    expect(s.get().groundDrops).toBe(before);
    expect(s.get().lastDropRemoved?.dropId).toBe("zz");
  });

  it("换图快照整表替换：旧掉落不留", () => {
    const s = withSnapshot(["a"]);
    const env = snapshotEnvelope(200, []);
    s.applyEnvelope(env, 300);
    expect(s.get().groundDrops.size).toBe(0);
  });
});
