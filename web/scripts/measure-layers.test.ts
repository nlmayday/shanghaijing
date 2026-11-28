import { describe, expect, it } from "vitest";
import { measureLayer } from "./measure-layers.ts";

describe("分层体积", () => {
  it("网络层单独打包能量出 gzip 大小", async () => {
    const size = await measureLayer({ id: "net", entry: "src/net/index.ts", limitGzipBytes: null });
    expect(size.gzipBytes).toBeGreaterThan(1000);
    expect(size.gzipBytes).toBeLessThan(60 * 1024);
  }, 60_000);
});
