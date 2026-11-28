import { describe, expect, it } from "vitest";
import { TEXT } from "../i18n/zh";
import { formatValue } from "./format";

describe("结果显示", () => {
  it("毫秒字段的 -1 表示仿真上限内未达成", () => {
    expect(formatValue("p50Ms", "-1")).toBe(TEXT.notReached);
    expect(formatValue("p50Ms", "7200000")).toBe("7200 s");
    expect(formatValue("p50", "-1")).toBe("-1");
  });

  it("对局时长缺静态估算输入的格显示“无静态估算”", () => {
    expect(formatValue("staticEstimateUnavailable", true)).toBe(TEXT.noStaticEstimate);
    expect(TEXT.noStaticEstimate).toBe("无静态估算");
  });
});
