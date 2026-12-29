// 总指挥 2026-12-26 手感裁定①：被怪打、自己没有目标时，自动选中打自己的那只（开着自动攻击时由调用方接着普攻）。
import { describe, expect, it } from "vitest";
import { EntityKind } from "../../gen/shj/v1/common_types_pb";
import { attackerToSelect } from "./auto-target";

const SELF = 1n;
const kinds = new Map<bigint, EntityKind>([[7n, EntityKind.MONSTER], [8n, EntityKind.PLAYER]]);
const kindOf = (id: bigint): EntityKind | undefined => kinds.get(id);

describe("被打时自动选中", () => {
  it("没有目标、被怪打：选中那只怪", () => {
    expect(attackerToSelect({ selfId: SELF, selected: null, sourceId: 7n, targetId: SELF, kindOf })).toBe(7n);
  });

  it("已有目标、打的不是自己、来源是玩家、来源不在视野：都不选", () => {
    expect(attackerToSelect({ selfId: SELF, selected: 9n, sourceId: 7n, targetId: SELF, kindOf })).toBeNull();
    expect(attackerToSelect({ selfId: SELF, selected: null, sourceId: 7n, targetId: 2n, kindOf })).toBeNull();
    expect(attackerToSelect({ selfId: SELF, selected: null, sourceId: 8n, targetId: SELF, kindOf })).toBeNull();
    expect(attackerToSelect({ selfId: SELF, selected: null, sourceId: 99n, targetId: SELF, kindOf })).toBeNull();
  });

  it("来源为 0（ISS-366：出手者在你视野外）：不选，也不去查实体 0", () => {
    const seen: bigint[] = [];
    const spy = (id: bigint): EntityKind | undefined => {
      seen.push(id);
      return kindOf(id);
    };
    expect(attackerToSelect({ selfId: SELF, selected: null, sourceId: 0n, targetId: SELF, kindOf: spy })).toBeNull();
    expect(seen).toEqual([]);
  });
});
