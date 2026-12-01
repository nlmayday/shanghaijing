import { describe, expect, it } from "vitest";
import { EntityKind } from "../gen/shj/v1/common_types_pb";
import { LifeState } from "../gen/shj/v1/world_combat_pb";
import { createDebugProbe, type ProbeSource } from "./debug-probe";

// P1-C14：e2e 断言读页面上的只读调试对象（实体表、自身、连接、死亡 tick），不比截图。只在开发/devhost 构建里挂到 window。
function source(over: Partial<ProbeSource> = {}): ProbeSource {
  return {
    self: () => ({ entityId: 1n, name: "甲", position: { xMm: 5000, yMm: 6000 }, hp: 80, hpMax: 100, lifeState: LifeState.ALIVE }),
    entities: () =>
      new Map([
        [7n, { id: 7n, kind: EntityKind.MONSTER, name: "m101", templateId: "m101", position: { xMm: 9000, yMm: 6000 }, hp: 40, hpMax: 90, lifeState: LifeState.ALIVE }],
        [9n, { id: 9n, kind: EntityKind.PLAYER, name: "乙", templateId: "", position: { xMm: 12000, yMm: 6000 }, hp: 100, hpMax: 100, lifeState: LifeState.ALIVE }],
      ]),
    net: () => "online",
    ...over,
  };
}

describe("调试对象（只读）", () => {
  it("自身：位置（米）、生命、是否存活", () => {
    expect(createDebugProbe(source()).self()).toEqual({ id: "1", name: "甲", x: 5, y: 6, hp: 80, hpMax: 100, alive: true });
  });

  it("实体表：ID 用字符串、位置换成米、种类与是否存活", () => {
    expect(createDebugProbe(source()).entities()).toEqual([
      { id: "7", kind: "monster", name: "m101", templateId: "m101", x: 9, y: 6, hp: 40, hpMax: 90, alive: true },
      { id: "9", kind: "player", name: "乙", templateId: "", x: 12, y: 6, hp: 100, hpMax: 100, alive: true },
    ]);
  });

  it("记录实体死亡时的服务端 tick（两端比较“同一 tick 收到死亡”用）", () => {
    const p = createDebugProbe(source());
    p.recordDeath(7n, 1234);
    expect(p.deaths()).toEqual([{ id: "7", tick: 1234 }]);
  });

  it("没有自身时 self 为 null；连接状态原样", () => {
    const p = createDebugProbe(source({ self: () => null }));
    expect(p.self()).toBeNull();
    expect(p.net()).toBe("online");
  });

  it("返回的是快照副本，外部改它不影响下一次读取", () => {
    const p = createDebugProbe(source());
    const list = p.entities() as unknown as { hp: number }[];
    (list[0] as { hp: number }).hp = 0;
    expect(p.entities()[0]?.hp).toBe(40);
  });
});

describe("位置纠正记录（P1-C14 第 6 步定位“被拉回”）", () => {
  it("纠正列表：tick、原因名、误差（米）、处理方式", async () => {
    const { CorrectionReason } = await import("../gen/shj/v1/world_pb");
    const p = createDebugProbe(
      source({
        corrections: () => [{ tick: 5, reason: CorrectionReason.BUDGET, errorMm: 2600, action: "snap", lastAcceptedSeq: 3, dropped: 1 }],
      }),
    );
    expect(p.corrections()).toEqual([{ tick: 5, reason: "BUDGET", errorM: 2.6, action: "snap" }]);
  });

  it("来源没给纠正时是空列表", () => {
    expect(createDebugProbe(source()).corrections()).toEqual([]);
  });
});
