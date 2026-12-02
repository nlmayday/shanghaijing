import { describe, expect, it } from "vitest";
import { displayVersion } from "./build-version";

describe("登录页版本串", () => {
  it("正式构建只显示版本号，不带提交哈希", () => {
    expect(displayVersion("0.3.1", "9f8e7d6c5b4a", false)).toBe("0.3.1");
  });

  it("开发构建带 7 位短哈希；没有构建标识时只显示版本号", () => {
    expect(displayVersion("0.3.1", "9f8e7d6c5b4a", true)).toBe("0.3.1+9f8e7d6");
    expect(displayVersion("0.3.1", "dev", true)).toBe("0.3.1");
  });
});
