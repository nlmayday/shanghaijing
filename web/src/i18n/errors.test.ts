import { describe, expect, it } from "vitest";
import { ErrorCode } from "../gen/shj/v1/errors_pb";
import { zhCN } from "./locales/zh-CN";
import { errorCopyKey } from "./errors";

const allCodes = Object.values(ErrorCode).filter((v): v is ErrorCode => typeof v === "number");

describe("错误码到文案键", () => {
  it("覆盖 errors.proto 的全部错误码，且每个键都在文案表里", () => {
    expect(allCodes.length).toBeGreaterThanOrEqual(5);
    for (const code of allCodes) {
      const key = errorCopyKey(code);
      expect(key, ErrorCode[code]).toMatch(/^loc\.err\./u);
      // A known code must have its own entry, not the fallback for unknown codes.
      expect(key, ErrorCode[code]).not.toBe("loc.err.unknown");
      expect(zhCN[key], key).toBeTruthy();
    }
  });

  it("不同错误码对应不同文案", () => {
    const keys = allCodes.map(errorCopyKey);
    expect(new Set(keys).size).toBe(keys.length);
  });

  it("未知的错误码（服务端更新而客户端未更新）落到通用文案", () => {
    expect(errorCopyKey(99999 as ErrorCode)).toBe("loc.err.unknown");
  });
});
