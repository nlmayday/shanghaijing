import { describe, expect, it } from "vitest";
import { createNavResume, hitByNearHostile, type NavResumeFacts } from "./nav-resume";

const CFG = { delayMs: 1000, nearM: 3, recentHitMs: 3000 };
const CLEAR: NavResumeFacts = { chasing: false, targetEngaged: false, hitByNearHostile: false };

describe("打完自动续走（总指挥 2026-12-29 裁定）", () => {
  it("被怪打自动反击打断的寻路：目标死了、3 米内没有别的敌人在打，等 1 秒续走同一任务，只续一次", () => {
    const r = createNavResume(CFG);
    r.autoEngaged();
    r.combatInterrupted("mq102");
    expect(r.tick(0, { ...CLEAR, chasing: true, targetEngaged: true })).toBeNull();
    expect(r.tick(100, CLEAR)).toBeNull();
    expect(r.tick(1099, CLEAR)).toBeNull();
    expect(r.tick(1100, CLEAR)).toBe("mq102");
    expect(r.tick(3000, CLEAR)).toBeNull();
  });

  it("等待中又有敌人在 3 米内打自己：重新计时", () => {
    const r = createNavResume(CFG);
    r.autoEngaged();
    r.combatInterrupted("mq102");
    expect(r.tick(0, CLEAR)).toBeNull();
    expect(r.tick(800, { ...CLEAR, hitByNearHostile: true })).toBeNull();
    expect(r.tick(1200, CLEAR)).toBeNull();
    expect(r.tick(2199, CLEAR)).toBeNull();
    expect(r.tick(2200, CLEAR)).toBe("mq102");
  });

  it("玩家自己点怪或选目标引起的追击打断：不续走", () => {
    const r = createNavResume(CFG);
    r.combatInterrupted("mq102");
    expect(r.tick(0, CLEAR)).toBeNull();
    expect(r.tick(5000, CLEAR)).toBeNull();
  });

  it("自动反击之后、续走之前玩家按方向键、点地面或手动选目标：不再续走", () => {
    const r = createNavResume(CFG);
    r.autoEngaged();
    r.combatInterrupted("mq102");
    r.tick(0, CLEAR);
    r.manual();
    expect(r.tick(5000, CLEAR)).toBeNull();
  });

  it("自动反击后玩家手动接管再被怪打：这次自动反击打断才算", () => {
    const r = createNavResume(CFG);
    r.autoEngaged();
    r.manual();
    r.combatInterrupted("mq102");
    expect(r.tick(5000, CLEAR)).toBeNull();
  });

  it("没有在寻路（任务 ID 为空）：什么也不做", () => {
    const r = createNavResume(CFG);
    r.autoEngaged();
    r.combatInterrupted(null);
    expect(r.tick(5000, CLEAR)).toBeNull();
  });

  it("pending 只表示有一次待续走（供界面与调试用）", () => {
    const r = createNavResume(CFG);
    expect(r.pending()).toBeNull();
    r.autoEngaged();
    r.combatInterrupted("mq102");
    expect(r.pending()).toBe("mq102");
  });
});

describe("hitByNearHostile：近处有敌人刚打过自己", () => {
  const at = new Map<bigint, { x: number; y: number } | null>([[1n, { x: 2, y: 0 }], [2n, { x: 10, y: 0 }], [3n, null]]);
  const posOf = (id: bigint) => at.get(id) ?? null;
  it("3 米内、3 秒内打过：是；远处、太久以前、已死（位置为 null）：否", () => {
    expect(hitByNearHostile(new Map([[1n, 9000]]), 10000, { x: 0, y: 0 }, posOf, CFG)).toBe(true);
    expect(hitByNearHostile(new Map([[2n, 9000]]), 10000, { x: 0, y: 0 }, posOf, CFG)).toBe(false);
    expect(hitByNearHostile(new Map([[1n, 6000]]), 10000, { x: 0, y: 0 }, posOf, CFG)).toBe(false);
    expect(hitByNearHostile(new Map([[3n, 9900]]), 10000, { x: 0, y: 0 }, posOf, CFG)).toBe(false);
  });
});
