import { create } from "@bufbuild/protobuf";
import { describe, expect, it } from "vitest";
import { CharacterDeleteViewSchema, CharacterLifecycleSchema, DeleteQuotaSchema } from "../../../gen/shj/v1/account_pb";
import { CharacterLifecycleState, DeleteBlockReason, DeleteNotice, RestoreBlockReason } from "../../../protocol/lifecycle-json";
import { lifecycleRoles, toDeleteView, toRoleLifecycle } from "./role-delete-map";

describe("服务端生命周期 → 选角屏视图", () => {
  it("回收期中：到期时刻原样取毫秒，没有空槽映射为 no_slot", () => {
    const l = create(CharacterLifecycleSchema, {
      characterId: "7",
      state: CharacterLifecycleState.PENDING_DELETE,
      purgeAtUnixMs: 1_800_000_000_000n,
      restoreBlock: RestoreBlockReason.NO_SLOT,
    });
    expect(toRoleLifecycle(l)).toEqual({ state: "pending_delete", purgeAtMs: 1_800_000_000_000, restoreBlock: "no_slot" });
  });

  it("回收期中且可恢复：restoreBlock 为 null；正常角色为 active", () => {
    const p = create(CharacterLifecycleSchema, { state: CharacterLifecycleState.PENDING_DELETE, purgeAtUnixMs: 5n });
    expect(toRoleLifecycle(p)).toEqual({ state: "pending_delete", purgeAtMs: 5, restoreBlock: null });
    expect(toRoleLifecycle(create(CharacterLifecycleSchema, { state: CharacterLifecycleState.ACTIVE }))).toEqual({ state: "active" });
  });

  it("按角色 ID 建表", () => {
    const roles = lifecycleRoles([
      create(CharacterLifecycleSchema, { characterId: "a", state: CharacterLifecycleState.ACTIVE }),
      create(CharacterLifecycleSchema, { characterId: "b", state: CharacterLifecycleState.PENDING_DELETE, purgeAtUnixMs: 9n }),
    ]);
    expect(Object.keys(roles)).toEqual(["a", "b"]);
    expect(roles["b"]?.state).toBe("pending_delete");
  });
});

describe("服务端删除视图 → 确认框视图", () => {
  it("阻止原因、提示事项、次数与回收期天数照服务端给的映射；未知枚举值丢弃", () => {
    const v = create(CharacterDeleteViewSchema, {
      characterId: "7",
      name: "甲",
      recycleDays: 7,
      blocks: [DeleteBlockReason.ONLINE, DeleteBlockReason.QUOTA, DeleteBlockReason.UNSPECIFIED],
      notices: [DeleteNotice.DIVIDEND, DeleteNotice.MARKET_ESCROW],
      quota: create(DeleteQuotaSchema, { used: 3, limit: 3, windowDays: 30, nextAvailableAtUnixMs: 1_800_000_000_000n }),
    });
    expect(toDeleteView(v)).toEqual({
      characterId: "7",
      name: "甲",
      recycleDays: 7,
      blocks: ["online", "quota"],
      notes: ["dividend", "market_escrow"],
      quota: { used: 3, limit: 3, windowDays: 30, nextAvailableAtMs: 1_800_000_000_000 },
    });
  });

  it("没到上限时下次可删时刻为 0，映射为 null；缺 quota 时全 0", () => {
    const v = create(CharacterDeleteViewSchema, { characterId: "7", quota: create(DeleteQuotaSchema, { used: 1, limit: 3, windowDays: 30 }) });
    expect(toDeleteView(v).quota.nextAvailableAtMs).toBeNull();
    expect(toDeleteView(create(CharacterDeleteViewSchema, {})).quota).toEqual({ used: 0, limit: 0, windowDays: 0, nextAvailableAtMs: null });
  });
});
