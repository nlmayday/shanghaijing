import { readFileSync } from "node:fs";
import { describe, expect, it } from "vitest";
import { measureLayer } from "./measure-layers.ts";

// 网络层没有单独的体积预算（budget.config.json 的 layers.net.limitGzipBytes 为 null）：它随世界模块懒加载，
// 计入世界模块预算。这里只核对能量出大小、且不超过世界模块的预算（原先写死 60 KB，协议增长后误挡推送，2026-12-08）。
const budget = JSON.parse(readFileSync(new URL("../budget.config.json", import.meta.url), "utf8")) as { categories: { id: string; limitGzipBytes: number }[] };
const worldLimit = budget.categories.find((c) => c.id === "world")?.limitGzipBytes ?? 0;

describe("分层体积", () => {
  it("网络层单独打包能量出 gzip 大小，且不超过它所在的世界模块预算", async () => {
    const size = await measureLayer({ id: "net", entry: "src/net/index.ts", limitGzipBytes: null });
    expect(worldLimit).toBeGreaterThan(0);
    expect(size.gzipBytes).toBeGreaterThan(1000);
    expect(size.gzipBytes).toBeLessThan(worldLimit);
  }, 60_000);
});
