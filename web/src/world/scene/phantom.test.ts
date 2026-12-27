import { describe, expect, it } from "vitest";
import { EntityKind } from "../../gen/shj/v1/common_types_pb";
import { entityAlpha, isPickable, PHANTOM_ALPHA, unitEntities } from "./phantom";

// P2-A11 幻影（后端 2026-12-26）：外观同所属妖王，不可选中、不出手；画成半透明，点选跳过（Tab 的候选只含怪物与木桩，本来就不含）。
describe("妖王幻影", () => {
  it("幻影不进点选候选，其他实体照常", () => {
    expect(isPickable(EntityKind.PHANTOM)).toBe(false);
    for (const k of [EntityKind.MONSTER, EntityKind.PLAYER, EntityKind.NPC, EntityKind.DUMMY]) expect(isPickable(k)).toBe(true);
  });

  it("幻影半透明，其他实体不透明", () => {
    expect(entityAlpha(EntityKind.PHANTOM)).toBe(PHANTOM_ALPHA);
    expect(PHANTOM_ALPHA).toBeGreaterThan(0);
    expect(PHANTOM_ALPHA).toBeLessThan(1);
    expect(entityAlpha(EntityKind.MONSTER)).toBe(1);
  });
});

// P2-C10 界碑实体（S07h，ENTITY_KIND_WAYSTONE）：不可攻击、不能当目标；地图烘焙的地标美术已经画了界碑，不再画成单位。
describe("界碑实体", () => {
  it("不进点选候选", () => {
    expect(isPickable(EntityKind.WAYSTONE)).toBe(false);
  });

  it("不画成单位：单位同步的输入去掉界碑，其他实体原样；没有界碑时原表照用（不每帧复制）", () => {
    const e = (kind: EntityKind) => ({ kind }) as never;
    const mixed = new Map<bigint, { kind: EntityKind }>([[1n, e(EntityKind.MONSTER)], [2n, e(EntityKind.WAYSTONE)], [3n, e(EntityKind.NPC)]]);
    expect([...unitEntities(mixed).keys()]).toEqual([1n, 3n]);
    const plain = new Map<bigint, { kind: EntityKind }>([[1n, e(EntityKind.MONSTER)]]);
    expect(unitEntities(plain)).toBe(plain);
  });

  it("同一张实体表连着取两次给同一份结果", () => {
    const mixed = new Map<bigint, { kind: EntityKind }>([[2n, { kind: EntityKind.WAYSTONE }]]);
    expect(unitEntities(mixed)).toBe(unitEntities(mixed));
  });
});
