import { describe, expect, it } from "vitest";
import { createMockCombat } from "./mock-combat";

const SELF = 1n;

function run(ms: number) {
  const combat = createMockCombat({ selfId: SELF, rand: () => 0.5 });
  const near = [{ id: 1000n, x: 1, y: 0 }, { id: 1001n, x: 0, y: 1.5 }];
  const seen: string[] = [];
  const revived: bigint[] = [];
  for (let t = 0; t <= ms; t += 50) {
    const out = combat.step(t, { x: 0, y: 0 }, near.filter((m) => !revived.includes(m.id)));
    for (const ev of out.events) seen.push(ev.event.case ?? "");
    revived.push(...out.revive);
  }
  return { seen, revived };
}

describe("模拟源的最小战斗（只给画面表现用，不是权威结果）", () => {
  it("自己周期性对身边的怪出招：施法开始、提交、伤害依次出现", () => {
    const { seen } = run(3000);
    const cast = seen.indexOf("castStarted");
    const dmg = seen.indexOf("damageDealt");
    expect(cast).toBeGreaterThanOrEqual(0);
    expect(dmg).toBeGreaterThan(cast);
    expect(seen).toContain("skillResolved");
  });

  it("怪物也对自己出招并造成伤害；怪物打死后播死亡，过一会儿重新刷", () => {
    const { seen, revived } = run(30000);
    expect(seen.filter((c) => c === "castStarted").length).toBeGreaterThan(10);
    expect(seen).toContain("entityDied");
    expect(revived.length).toBeGreaterThan(0);
  });
});
