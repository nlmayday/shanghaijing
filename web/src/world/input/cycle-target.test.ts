import { describe, expect, it } from "vitest";
import { nextTargetId, type CycleCandidate } from "./cycle-target";

const at = (id: bigint, xMm: number, yMm = 0): CycleCandidate => ({ id, position: { xMm, yMm } });
const SELF = { xMm: 0, yMm: 0 };

describe("目标切换：最近距离轮换", () => {
  it("没有选中时选最近的", () => {
    expect(nextTargetId([at(1n, 9000), at(2n, 3000), at(3n, 6000)], SELF, null)).toBe(2n);
  });

  it("已选中时按距离由近到远轮到下一个，到最远后回到最近", () => {
    const list = [at(1n, 9000), at(2n, 3000), at(3n, 6000)];
    expect(nextTargetId(list, SELF, 2n)).toBe(3n);
    expect(nextTargetId(list, SELF, 3n)).toBe(1n);
    expect(nextTargetId(list, SELF, 1n)).toBe(2n);
  });

  it("当前选中的不在候选里（已离开或死亡）时选最近的", () => {
    expect(nextTargetId([at(1n, 9000), at(2n, 3000)], SELF, 99n)).toBe(2n);
  });

  it("距离相同按实体 ID 排序，结果稳定", () => {
    const list = [at(5n, 4000), at(4n, -4000), at(6n, 0, 4000)];
    expect(nextTargetId(list, SELF, null)).toBe(4n);
    expect(nextTargetId(list, SELF, 4n)).toBe(5n);
    expect(nextTargetId(list, SELF, 5n)).toBe(6n);
  });

  it("只有一个候选且已选中时仍返回它；没有候选返回 null", () => {
    expect(nextTargetId([at(1n, 100)], SELF, 1n)).toBe(1n);
    expect(nextTargetId([], SELF, null)).toBeNull();
    expect(nextTargetId([], SELF, 7n)).toBeNull();
  });

  it("不修改传入的候选数组", () => {
    const list = [at(1n, 9000), at(2n, 3000)];
    nextTargetId(list, SELF, null);
    expect(list.map((c) => c.id)).toEqual([1n, 2n]);
  });
});
