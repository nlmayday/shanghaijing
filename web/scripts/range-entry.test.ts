// 本机试验场入口开关（__SHJ_RANGE__，P1-D15 配套）：只在 make range 起的 vite 开发服务（VITE_SHJ_RANGE=1）里打开；
// 开发机部署构建与正式发布构建一律关闭（入口那段代码随之被摇树去掉）。
import { describe, expect, it } from "vitest";
import { rangeEntryFor } from "./range-entry.ts";

describe("试验场入口开关", () => {
  it("开发服务且 VITE_SHJ_RANGE=1：打开", () => {
    expect(rangeEntryFor("development", "1")).toBe(true);
  });

  it("没有 VITE_SHJ_RANGE 或不是 1：关闭", () => {
    expect(rangeEntryFor("development", undefined)).toBe(false);
    expect(rangeEntryFor("development", "0")).toBe(false);
  });

  it("开发机部署构建与正式构建：即使带了变量也关闭", () => {
    expect(rangeEntryFor("devhost", "1")).toBe(false);
    expect(rangeEntryFor("production", "1")).toBe(false);
  });
});
