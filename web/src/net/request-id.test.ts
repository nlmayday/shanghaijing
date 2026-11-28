import { describe, expect, it } from "vitest";
import { createRequestIdGenerator, sequentialRequestIds } from "./request-id";

describe("请求 ID 生成器", () => {
  it("确定性实现按序号生成，可重放", () => {
    const a = sequentialRequestIds("t");
    const b = sequentialRequestIds("t");
    expect([a(), a(), a()]).toEqual(["t-1", "t-2", "t-3"]);
    expect([b(), b()]).toEqual(["t-1", "t-2"]);
  });

  it("正式实现：会话前缀加递增序号，互不重复", () => {
    let n = 0;
    const gen = createRequestIdGenerator(() => `s${(n += 1)}`);
    const ids = Array.from({ length: 1000 }, gen);
    expect(new Set(ids).size).toBe(1000);
    expect(ids[0]).toBe("s1-1");
    expect(ids[999]).toBe("s1-1000");
  });

  it("默认会话前缀来自浏览器随机 UUID", () => {
    const gen = createRequestIdGenerator();
    expect(gen()).toMatch(/^[0-9a-f-]{36}-1$/u);
  });
});
