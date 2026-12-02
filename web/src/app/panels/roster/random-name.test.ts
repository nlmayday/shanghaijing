import { describe, expect, it } from "vitest";
import { advisoryNameIssue, nameLength, NAME_RULES } from "./roster-data";
import { randomRoleName } from "./random-name";

/** 依次返回给定数的随机源，用完循环。 */
const seq = (...values: number[]): (() => number) => {
  let i = 0;
  return () => values[i++ % values.length] ?? 0;
};

describe("随机角色名", () => {
  it("同一个随机源给出同一个名字", () => {
    expect(randomRoleName(seq(0.1, 0.5, 0.9))).toBe(randomRoleName(seq(0.1, 0.5, 0.9)));
  });

  it("不同随机值给出不同名字", () => {
    expect(randomRoleName(seq(0, 0))).not.toBe(randomRoleName(seq(0.99, 0.99)));
  });

  it("任意随机值给出的名字都通过客户端预检（只含汉字、长度在范围内）", () => {
    for (let i = 0; i < 100; i += 1) {
      const name = randomRoleName(seq(i / 100, (i * 7) % 100 / 100));
      expect(advisoryNameIssue(name), name).toBeNull();
      expect(nameLength(name)).toBeGreaterThanOrEqual(NAME_RULES.minChars);
      expect(nameLength(name)).toBeLessThanOrEqual(NAME_RULES.maxChars);
    }
  });

  it("随机值取到 1 附近也不越界", () => {
    expect(() => randomRoleName(seq(0.9999999))).not.toThrow();
    expect(randomRoleName(seq(0.9999999)).length).toBeGreaterThan(0);
  });
});
