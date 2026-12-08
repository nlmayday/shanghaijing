import { describe, expect, it } from "vitest";
import { ErrorCode } from "../gen/shj/v1/errors_pb";
import { zhCN } from "./locales/zh-CN";
import { errorCopyKey } from "./errors";

const allCodes = Object.values(ErrorCode).filter((v): v is ErrorCode => typeof v === "number");

describe("错误码到文案键", () => {
  // DEC-2026-171⑤：后端可以先推新错误码，前端随后补中文。缺中文的错误码在界面上显示通用文案，
  // 这里只报警告、不判失败；已有的文案仍不能为空。
  it("每个错误码都得到 loc.err.* 键；缺中文的落到通用文案并报警告，不判失败", () => {
    expect(allCodes.length).toBeGreaterThanOrEqual(5);
    const missing: string[] = [];
    for (const code of allCodes) {
      const key = errorCopyKey(code);
      expect(key, ErrorCode[code]).toMatch(/^loc\.err\./u);
      if (key === "loc.err.unknown") missing.push(ErrorCode[code] ?? String(code));
      else expect(zhCN[key], key).toBeTruthy();
    }
    if (missing.length > 0) console.warn(`错误码缺中文文案，界面显示通用文案（请补 loc.err.*）：${missing.join(", ")}`);
    expect(zhCN["loc.err.unknown"]).toBeTruthy();
  });

  it("有中文的错误码各自对应不同文案", () => {
    const keys = allCodes.map(errorCopyKey).filter((k) => k !== "loc.err.unknown");
    expect(new Set(keys).size).toBe(keys.length);
  });

  it("未知的错误码（服务端更新而客户端未更新）落到通用文案", () => {
    expect(errorCopyKey(99999 as ErrorCode)).toBe("loc.err.unknown");
  });
});
