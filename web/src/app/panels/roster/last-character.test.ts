import { describe, expect, it } from "vitest";
import { readLastCharacter, writeLastCharacter } from "./last-character";

const mem = () => {
  const m = new Map<string, string>();
  return { getItem: (k: string) => m.get(k) ?? null, setItem: (k: string, v: string) => void m.set(k, v) };
};

describe("刚才进入世界的角色（本标签页会话内记住，刷新后回选角时选中）", () => {
  it("写入后能读回；没写过为空；没有存储时为空且不抛错", () => {
    const s = mem();
    expect(readLastCharacter(s)).toBeNull();
    writeLastCharacter(s, "c9");
    expect(readLastCharacter(s)).toBe("c9");
    expect(readLastCharacter(null)).toBeNull();
    expect(() => writeLastCharacter(null, "c1")).not.toThrow();
  });
});
