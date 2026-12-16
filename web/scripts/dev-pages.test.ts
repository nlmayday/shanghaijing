// 开发页开关（__SHJ_DEV_PAGES__）：开发机部署构建（--mode devhost）与本机开发服务器打开，正式发布构建（vite build）关闭。
import { describe, expect, it } from "vitest";
import { devPagesFor } from "./dev-pages.ts";

describe("开发页开关", () => {
  it("正式发布构建关闭", () => {
    expect(devPagesFor("production")).toBe(false);
  });

  it("开发机部署构建与开发服务器打开（测试机能开 #/world?sprite=qmj）", () => {
    expect(devPagesFor("devhost")).toBe(true);
    expect(devPagesFor("development")).toBe(true);
  });
});
